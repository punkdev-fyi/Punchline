//go:build windows

package desktop

import (
	"testing"

	"github.com/thescottbot/punchline/internal/hotkey"
)

func TestEverySupportedKeyHasAVirtualKey(t *testing.T) {
	for _, key := range hotkey.Supported() {
		if _, ok := virtualKeyByKey[key]; !ok {
			t.Errorf("no VK for %s", key)
		}
	}
	if len(virtualKeyByKey) != len(hotkey.Supported()) || len(keyByVirtualKey) != len(virtualKeyByKey) {
		t.Errorf("tables differ: %d %d %d", len(virtualKeyByKey), len(keyByVirtualKey), len(hotkey.Supported()))
	}
	if virtualKeyByKey["F13"] != 0x7C || virtualKeyByKey["F24"] != 0x87 {
		t.Error("F13/F24 codes")
	}
}
