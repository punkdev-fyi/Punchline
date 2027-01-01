// Package zoom maps logical magnification onto device-specific absolute
// zoom values. Adapters use it; the application core never sees raw values.
package zoom

import "math"

// Range is a device's absolute zoom control range.
type Range struct {
	Min, Max, Step, Default int32
}

// Valid reports whether the range describes a usable zoom control.
func (limits Range) Valid() bool { return limits.Max > limits.Min }

// Clamp limits magnification to [1, maxMagnification]. A maximum below 1 is treated as 1.
func Clamp(magnification, maxMagnification float64) float64 {
	if maxMagnification < 1 || math.IsNaN(maxMagnification) {
		maxMagnification = 1
	}
	if math.IsNaN(magnification) || magnification < 1 {
		return 1
	}
	if magnification > maxMagnification {
		return maxMagnification
	}
	return magnification
}

// ToRaw maps magnification (1 = Min, maxMagnification = Max) linearly onto limits, aligned to Step
// from Min and clamped to the range.
func ToRaw(magnification, maxMagnification float64, limits Range) int32 {
	if !limits.Valid() || maxMagnification <= 1 {
		return limits.Min
	}
	magnification = Clamp(magnification, maxMagnification)
	span := float64(limits.Max - limits.Min)
	raw := float64(limits.Min) + (magnification-1)/(maxMagnification-1)*span
	step := float64(limits.Step)
	if step > 0 {
		raw = float64(limits.Min) + math.Round((raw-float64(limits.Min))/step)*step
	} else {
		raw = math.Round(raw)
	}
	if raw > float64(limits.Max) {
		raw = float64(limits.Max)
	}
	if raw < float64(limits.Min) {
		raw = float64(limits.Min)
	}
	return int32(raw)
}

// FromRaw is the inverse of ToRaw.
func FromRaw(raw int32, maxMagnification float64, limits Range) float64 {
	if !limits.Valid() || maxMagnification <= 1 {
		return 1
	}
	if raw < limits.Min {
		raw = limits.Min
	}
	if raw > limits.Max {
		raw = limits.Max
	}
	return 1 + float64(raw-limits.Min)/float64(limits.Max-limits.Min)*(maxMagnification-1)
}
