package zoom

import (
	"math"
	"testing"
)

func TestToRaw(t *testing.T) {
	limits := Range{Min: 100, Max: 400, Step: 1}
	cases := []struct {
		magnification, max float64
		want               int32
	}{
		{1, 4, 100}, {4, 4, 400}, {2, 4, 200}, {2.5, 4, 250},
		{0, 4, 100}, {9, 4, 400}, {math.NaN(), 4, 100},
		{2, 1, 100}, // no magnification available
	}
	for _, example := range cases {
		if got := ToRaw(example.magnification, example.max, limits); got != example.want {
			t.Errorf("ToRaw(%v,%v) = %d; want %d", example.magnification, example.max, got, example.want)
		}
	}
}

func TestToRawStepAligned(t *testing.T) {
	limits := Range{Min: 0, Max: 10, Step: 4}
	if got := ToRaw(1.5, 2, limits); got != 4 { // 5 -> nearest step 4
		t.Errorf("got %d", got)
	}
	if got := ToRaw(2, 2, limits); got != 10 { // 12 clamped to max
		t.Errorf("got %d", got)
	}
}

func TestInvalidRange(t *testing.T) {
	limits := Range{Min: 5, Max: 5}
	if ToRaw(2, 2, limits) != 5 || FromRaw(5, 2, limits) != 1 {
		t.Error("invalid range not handled")
	}
}

func TestRoundTrip(t *testing.T) {
	limits := Range{Min: 100, Max: 500, Step: 1}
	for _, magnification := range []float64{1, 1.5, 2, 3, 4} {
		if got := FromRaw(ToRaw(magnification, 4, limits), 4, limits); math.Abs(got-magnification) > 0.01 {
			t.Errorf("%v -> %v", magnification, got)
		}
	}
}
