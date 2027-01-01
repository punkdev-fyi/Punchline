//go:build darwin

package desktop

import (
	"testing"

	"github.com/thescottbot/punchline/internal/hotkey"
)

func TestEverySupportedKeyIsMappedOrExcluded(t *testing.T) {
	for _, key := range hotkey.Supported() {
		_, mapped := codeByKey[key]
		if mapped == unsupportedOnMac[key] {
			t.Errorf("%s: mapped=%v excluded=%v", key, mapped, unsupportedOnMac[key])
		}
	}
	for key := range codeByKey {
		if !hotkey.IsSupported(key) {
			t.Errorf("%s mapped but not a supported key", key)
		}
	}
	if codeByKey["F13"] != 0x69 || codeByKey["F14"] != 0x6B {
		t.Error("F13/F14 codes")
	}
	seen := map[uint16]hotkey.Key{}
	for key, code := range codeByKey {
		if other, taken := seen[code]; taken {
			t.Errorf("code 0x%02X used by %s and %s", code, key, other)
		}
		seen[code] = key
	}
}

// The two Enter keys are separate keys on macOS. Binding one leaves the other to
// other applications (DCU-030).
func TestKeypadEnterIsItsOwnKey(t *testing.T) {
	if captured := keyByCode[0x4C]; captured != "NumEnter" {
		t.Errorf("keypad Enter captured as %q", captured)
	}
	if captured := keyByCode[0x24]; captured != "Enter" {
		t.Errorf("Return captured as %q", captured)
	}
	if code, bindable := codeByKey["NumEnter"]; !bindable || code != 0x4C {
		t.Errorf("NumEnter registers code 0x%02X, bindable %v", code, bindable)
	}
}
