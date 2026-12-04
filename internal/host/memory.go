package host

// StartMarginGB is the commit memory an x86-64 WHPX VM needs beyond its guest
// RAM: QEMU's own allocations and the graphics path.
const StartMarginGB = 1.0

// Arm64StartMarginGB is the commit memory an ARM64 TCG VM needs beyond its
// guest RAM: 2 GiB TCG JIT translation buffer (tb-size=2048) plus 1 GiB
// BAR2/vGPU overhead.
const Arm64StartMarginGB = 3.0

// StartMarginForVM returns the host commit memory margin needed beyond guest RAM.
func StartMarginForVM(isArm64 bool) float64 {
	if isArm64 {
		return Arm64StartMarginGB
	}
	return StartMarginGB
}

// memoryChoices are the sizes the UI offers (GB).
var memoryChoices = []float64{4, 6, 8, 12, 16, 24, 32, 48, 64}

// RecommendedMemoryGB is the largest offered size that fits both in 60% of
// physical RAM and in the commit memory free now (minus StartMarginGB and 2 GB
// headroom for the host). At least 4.
func RecommendedMemoryGB(rep Report) float64 {
	return RecommendedMemoryGBForVM(rep, false)
}

// RecommendedMemoryGBForVM computes the recommended guest memory size for
// either an x86-64 WHPX or ARM64 TCG VM.
func RecommendedMemoryGBForVM(rep Report, isArm64 bool) float64 {
	limit := rep.TotalRAMGB * 0.6
	if rep.CommitAvailGB > 0 {
		if c := rep.CommitAvailGB - StartMarginForVM(isArm64) - 2; c < limit {
			limit = c
		}
	}
	best := memoryChoices[0]
	for _, m := range memoryChoices {
		if m <= limit {
			best = m
		}
	}
	return best
}
