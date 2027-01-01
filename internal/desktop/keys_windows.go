//go:build windows

package desktop

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/thescottbot/punchline/internal/hotkey"
)

// Virtual-key codes for each supported key name. Punctuation names follow
// the US layout position of the OEM key.
var virtualKeyByKey = func() map[hotkey.Key]uint32 {
	table := map[hotkey.Key]uint32{
		"NumMultiply": 0x6A, "NumAdd": 0x6B, "NumSubtract": 0x6D, "NumDecimal": 0x6E, "NumDivide": 0x6F,
		"Space": 0x20, "Tab": 0x09, "Enter": 0x0D, "Backspace": 0x08,
		"Insert": 0x2D, "Delete": 0x2E, "Home": 0x24, "End": 0x23, "PageUp": 0x21, "PageDown": 0x22,
		"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
		"Pause": 0x13, "ScrollLock": 0x91, "PrintScreen": 0x2C, "Menu": 0x5D,
		"Minus": 0xBD, "Equals": 0xBB, "LeftBracket": 0xDB, "RightBracket": 0xDD, "Backslash": 0xDC,
		"Semicolon": 0xBA, "Quote": 0xDE, "Backquote": 0xC0, "Comma": 0xBC, "Period": 0xBE, "Slash": 0xBF,
		"VolumeMute": 0xAD, "VolumeDown": 0xAE, "VolumeUp": 0xAF,
		"MediaNext": 0xB0, "MediaPrevious": 0xB1, "MediaStop": 0xB2, "MediaPlayPause": 0xB3,
	}
	for i := 0; i < 24; i++ {
		table[hotkey.Key(fmt.Sprintf("F%d", i+1))] = 0x70 + uint32(i)
	}
	for i := 0; i < 26; i++ {
		table[hotkey.Key(string(rune('A'+i)))] = 0x41 + uint32(i)
	}
	for i := 0; i < 10; i++ {
		table[hotkey.Key(string(rune('0'+i)))] = 0x30 + uint32(i)
		table[hotkey.Key(fmt.Sprintf("Num%d", i))] = 0x60 + uint32(i)
	}
	return table
}()

var keyByVirtualKey = func() map[uint32]hotkey.Key {
	table := make(map[uint32]hotkey.Key, len(virtualKeyByKey))
	for key, rawValue := range virtualKeyByKey {
		table[rawValue] = key
	}
	return table
}()

func isModifierKey(virtualKey uint32) bool {
	switch virtualKey {
	case 0x10, 0x11, 0x12, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C:
		return true
	}
	return false
}

// winHotkeys registers hot keys with RegisterHotKey on the shell's window
// (no modifiers, MOD_NOREPEAT). The handle is the hot key ID.
type winHotkeys struct{ window windows.HWND }

func (native winHotkeys) register(key hotkey.Key, id uint32) (any, error) {
	virtualKey, ok := virtualKeyByKey[key]
	if !ok {
		return nil, fmt.Errorf("%s: %w", key, hotkey.ErrUnsupportedKey)
	}
	result, _, err := procRegisterHotKey.Call(uintptr(native.window), uintptr(id), modNoRepeat, uintptr(virtualKey))
	if result == 0 {
		var errorNumber windows.Errno
		if errors.As(err, &errorNumber) && errorNumber == errorHotkeyAlreadyRegistered {
			return nil, fmt.Errorf("%s is in use by another application or reserved by Windows: %w", key, hotkey.ErrUnavailable)
		}
		return nil, fmt.Errorf("%s: %v: %w", key, err, hotkey.ErrUnavailable)
	}
	return id, nil
}

func (native winHotkeys) unregister(registration any) {
	if id, ok := registration.(uint32); ok {
		procUnregisterHotKey.Call(uintptr(native.window), uintptr(id))
	}
}
