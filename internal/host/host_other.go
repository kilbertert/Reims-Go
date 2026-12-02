//go:build !windows

package host

import (
	"fmt"
	"runtime"
)

// Inspect returns basic host facts on non-Windows dev machines (e.g., macOS).
func Inspect(dataRoot string) Report {
	presets, rec := RecommendDisplayPresets(nil)
	return Report{
		OS:                    runtime.GOOS,
		Arch:                  runtime.GOARCH,
		LogicalCPUs:           runtime.NumCPU(),
		CPUTopology:           DefaultCPUTopology(runtime.NumCPU()),
		DataRoot:              dataRoot,
		WHPX:                  WHPXUnsupported,
		RecommendedResolution: rec,
		DisplayPresets:        presets,
		Audio:                 ProbeAudio(),
	}
}

func PinProcessToPCores(pid uint32, mask uint64) error {
	return SetProcessAffinityMask(pid, mask)
}

func SetProcessAffinityMask(pid uint32, mask uint64) error {
	return fmt.Errorf("process CPU affinity is only supported on Windows (current OS: %s)", runtime.GOOS)
}

func GetProcessAffinityMask(pid uint32) (uint64, uint64, error) {
	return 0, 0, fmt.Errorf("process CPU affinity is only supported on Windows (current OS: %s)", runtime.GOOS)
}

func DisableProcessPowerThrottling(pid uint32) error {
	return fmt.Errorf("process power throttling control is only supported on Windows (current OS: %s)", runtime.GOOS)
}

func SetProcessAboveNormalPriority(pid uint32, aboveNormal bool) error {
	return fmt.Errorf("process priority control is only supported on Windows (current OS: %s)", runtime.GOOS)
}

func EnableWHPXElevated() error {
	return fmt.Errorf("WHPX elevation is only supported on Windows (current OS: %s)", runtime.GOOS)
}
