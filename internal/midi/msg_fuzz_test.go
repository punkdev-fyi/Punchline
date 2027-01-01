package midi

import "testing"

// Any three bytes must decode to values a binding can hold, and describe
// themselves without a panic.
func FuzzDecode(f *testing.F) {
	f.Add(byte(0xb0), byte(32), byte(127))
	f.Add(byte(0xf8), byte(0), byte(0))
	f.Fuzz(func(t *testing.T, status, first, second byte) {
		decoded := Decode(status, first, second)
		if decoded.Number > 127 || decoded.Value > 127 || decoded.Channel > 16 {
			t.Fatalf("out of range: %+v", decoded)
		}
		if (decoded.Kind == Other) != (decoded.Channel == 0) {
			t.Fatalf("channel and kind disagree: %+v", decoded)
		}
		if decoded.IsPress() && decoded.IsRealtime() {
			t.Fatalf("a system message counted as a press: %+v", decoded)
		}
		if decoded.String() == "" {
			t.Fatalf("no description: %+v", decoded)
		}
	})
}
