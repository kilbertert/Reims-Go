package host

import (
	"fmt"
	"math/bits"
	"strings"
)

// Optimization summarizes the probed host availability and recommendation for
// one hardware/runtime optimization toggle.
type Optimization struct {
	ID          string `json:"id"`
	Status      string `json:"status"` // recommended | available | experimental | auto | unavailable
	Supported   bool   `json:"supported"`
	Recommended bool   `json:"recommended"`
	Detail      string `json:"detail,omitempty"`
}

// CanSafelyPinPCores reports whether pinning an x86-64 WHPX QEMU process with
// vmCPUs vCPUs exclusively to the host's P-cores is safe without oversubscribing
// logical CPUs.
func CanSafelyPinPCores(rep Report, vmCPUs int) (bool, int) {
	return CanSafelyPinPCoresForVM(rep, vmCPUs, false)
}

// CanSafelyPinPCoresForVM reports whether pinning a QEMU process with vmCPUs
// vCPUs exclusively to the host's P-cores is safe.
//
// For x86-64 WHPX VMs, idle vCPUs execute HLT in hardware, so comparing against
// P-core logical threads (pThreads >= vmCPUs+1) avoids oversubscription on
// non-SMT hybrid CPUs such as Arrow Lake (6P/6T + 8E).
//
// For ARM64 MTTCG VMs (isArm64=true), every vCPU is a CPU-bound JIT thread and
// XNU executes synchronous cross-vCPU TLBI barriers and non-paravirtualized
// spinlocks. Sharing SMT siblings on the same physical P-core causes severe
// lock-holder preemption stalls, so pinning requires dedicated physical P-core
// headroom (PCoreCount >= vmCPUs+1).
func CanSafelyPinPCoresForVM(rep Report, vmCPUs int, isArm64 bool) (bool, int) {
	pThreads := len(rep.PCoreLogicalCPUs)
	if pThreads == 0 {
		pThreads = rep.PCoreCount
	}
	if !rep.HasHybridCores || rep.PCoreMask == 0 || pThreads <= 0 || vmCPUs <= 0 {
		if isArm64 && rep.PCoreCount > 0 {
			return false, rep.PCoreCount
		}
		return false, pThreads
	}
	if isArm64 {
		pCores := rep.PCoreCount
		if pCores <= 0 {
			pCores = pThreads
		}
		return pCores >= vmCPUs+1, pCores
	}
	return pThreads >= vmCPUs+1, pThreads
}

// MaxArm64TCGCPUs returns the maximum vCPU count that remains responsive under
// cross-architecture QEMU ARM64 MTTCG on this host. Above 4-6 vCPUs (or beyond
// physical P-core headroom on hybrid CPUs), synchronous cross-vCPU TLBI
// rendezvous and XNU spinlock contention cause multi-minute boot stalls.
func MaxArm64TCGCPUs(rep Report) int {
	limit := 6
	if rep.HasHybridCores && rep.PCoreCount > 0 {
		pCap := max(4, rep.PCoreCount-1)
		if pCap < limit {
			limit = pCap
		}
	}
	if rep.LogicalCPUs > 0 && limit > rep.LogicalCPUs {
		limit = rep.LogicalCPUs
	}
	if limit < 1 {
		limit = 1
	}
	return limit
}

// AffinityPlan describes the safest CPU affinity mask to apply to a running
// QEMU process on a hybrid host without oversubscribing logical CPUs.
type AffinityPlan struct {
	Mode        string // "pcores" | "non_lpe" | "all"
	Mask        uint64
	MaskHex     string
	CoreCount   int
	ThreadCount int
	PThreads    int
	PCores      int
}

// SelectSafeAffinity chooses P-core-only pinning for an x86-64 WHPX VM when
// P-core logical CPUs have headroom (>= vmCPUs+1), falling back to P+E (no
// LP-E) or all CPUs.
func SelectSafeAffinity(rep Report, vmCPUs int) AffinityPlan {
	return SelectSafeAffinityForVM(rep, vmCPUs, false)
}

// SelectSafeAffinityForVM chooses the safest affinity mask for an x86-64 WHPX
// or ARM64 MTTCG VM without oversubscribing P-cores.
func SelectSafeAffinityForVM(rep Report, vmCPUs int, isArm64 bool) AffinityPlan {
	pThreads := len(rep.PCoreLogicalCPUs)
	if pThreads == 0 {
		pThreads = rep.PCoreCount
	}
	pCores := rep.PCoreCount
	if pCores <= 0 {
		pCores = pThreads
	}
	ok, _ := CanSafelyPinPCoresForVM(rep, vmCPUs, isArm64)
	if ok {
		return AffinityPlan{
			Mode:        "pcores",
			Mask:        rep.PCoreMask,
			MaskHex:     rep.PCoreMaskHex,
			CoreCount:   rep.PCoreCount,
			ThreadCount: pThreads,
			PThreads:    pThreads,
			PCores:      pCores,
		}
	}
	if rep.LPECoreCount > 0 && rep.NonLPEMask > 0 && vmCPUs > 0 {
		nonLPEThreads := len(rep.NonLPELogicalCPUs)
		if nonLPEThreads == 0 {
			nonLPEThreads = bits.OnesCount64(rep.NonLPEMask)
		}
		if nonLPEThreads >= vmCPUs+1 {
			hex := rep.NonLPEMaskHex
			if hex == "" {
				hex = fmt.Sprintf("0x%X", rep.NonLPEMask)
			}
			return AffinityPlan{
				Mode:        "non_lpe",
				Mask:        rep.NonLPEMask,
				MaskHex:     hex,
				CoreCount:   rep.PCoreCount + rep.ECoreCount,
				ThreadCount: nonLPEThreads,
				PThreads:    pThreads,
				PCores:      pCores,
			}
		}
	}
	return AffinityPlan{
		Mode:     "all",
		PThreads: pThreads,
		PCores:   pCores,
	}
}

// EvaluateOptimizations combines host capability probes with the active
// runtime's patch list so the UI can show accurate, self-explanatory guidance
// for every optimization toggle without guessing.
func EvaluateOptimizations(rep Report, runtimePatches []string) []Optimization {
	hasPatch := func(substr string) bool {
		for _, p := range runtimePatches {
			if strings.Contains(strings.ToLower(p), strings.ToLower(substr)) {
				return true
			}
		}
		return false
	}

	var out []Optimization

	// 1. P-Core affinity pinning (hybrid Intel CPUs)
	if rep.HasHybridCores {
		detail := fmt.Sprintf("%dP+%dE", rep.PCoreCount, rep.ECoreCount)
		if len(rep.PCoreLogicalCPUs) > 0 {
			detail = fmt.Sprintf("%dP(%dT)+%dE", rep.PCoreCount, len(rep.PCoreLogicalCPUs), rep.ECoreCount)
		}
		if rep.LPECoreCount > 0 {
			detail += fmt.Sprintf("+%dLPE", rep.LPECoreCount)
		}
		out = append(out, Optimization{
			ID:          "pcore_pin",
			Status:      "recommended",
			Supported:   true,
			Recommended: true,
			Detail:      detail,
		})
	} else {
		out = append(out, Optimization{
			ID:        "pcore_pin",
			Status:    "unavailable",
			Supported: false,
		})
	}

	// 2. WHPX kernel-irqchip (APIC emulation in Hyper-V)
	switch {
	case rep.WHPX != WHPXReady || !rep.WHPXCaps.KernelIrqchipAvailable:
		out = append(out, Optimization{
			ID:        "kernel_irqchip",
			Status:    "unavailable",
			Supported: false,
		})
	case !rep.NeedsColdRebootWorkaround:
		// Windows 11 / Server 2022+: QEMU enables kernel-irqchip by default,
		// unless NestedVirtualization property probe fails (e.g. hr=0x80370302)
		// on an unpatched runtime.
		if rep.WHPXCaps.NestedVirtProperty {
			out = append(out, Optimization{
				ID:          "kernel_irqchip",
				Status:      "recommended",
				Supported:   true,
				Recommended: true,
			})
		} else if hasPatch("nested-virt-nonfatal") {
			out = append(out, Optimization{
				ID:          "kernel_irqchip",
				Status:      "recommended",
				Supported:   true,
				Recommended: true,
				Detail:      "win11-nested-virt-nonfatal",
			})
		} else {
			out = append(out, Optimization{
				ID:        "kernel_irqchip",
				Status:    "unavailable",
				Supported: false,
				Detail:    rep.WHPXCaps.NestedVirtProbeError,
			})
		}
	default:
		// Windows 10: requires startup-ipis patch in runtime for multi-core boot.
		if hasPatch("startup-ipis") {
			out = append(out, Optimization{
				ID:        "kernel_irqchip",
				Status:    "experimental",
				Supported: true,
				Detail:    "win10-startup-ipis",
			})
		} else {
			out = append(out, Optimization{
				ID:        "kernel_irqchip",
				Status:    "unavailable",
				Supported: false,
				Detail:    "win10-needs-patch",
			})
		}
	}

	// 3. Win10 cold-reboot compensation
	if rep.NeedsColdRebootWorkaround {
		out = append(out, Optimization{
			ID:          "cold_reboot",
			Status:      "auto",
			Supported:   true,
			Recommended: true,
		})
	} else {
		out = append(out, Optimization{
			ID:        "cold_reboot",
			Status:    "unavailable",
			Supported: false,
		})
	}

	// 4. Discrete Vulkan GPU acceleration
	if rep.RecommendedGPU != nil && rep.RecommendedGPU.Compat == GPUCompatUnsupported {
		out = append(out, Optimization{
			ID:        "discrete_gpu",
			Status:    "unavailable",
			Supported: false,
			Detail:    rep.RecommendedGPU.Name,
		})
	} else if rep.RecommendedGPU != nil && rep.RecommendedGPU.Compat == GPUCompatWarn {
		out = append(out, Optimization{
			ID:        "discrete_gpu",
			Status:    "experimental",
			Supported: true,
			Detail:    rep.RecommendedGPU.Name,
		})
	} else if rep.RecommendedGPU != nil && rep.RecommendedGPU.Kind == GPUDiscrete {
		out = append(out, Optimization{
			ID:          "discrete_gpu",
			Status:      "recommended",
			Supported:   true,
			Recommended: true,
			Detail:      rep.RecommendedGPU.Name,
		})
	} else if rep.RecommendedGPU != nil {
		out = append(out, Optimization{
			ID:        "discrete_gpu",
			Status:    "available",
			Supported: true,
			Detail:    rep.RecommendedGPU.Name,
		})
	} else {
		out = append(out, Optimization{
			ID:        "discrete_gpu",
			Status:    "unavailable",
			Supported: false,
		})
	}

	return out
}
