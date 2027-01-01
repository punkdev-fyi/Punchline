// Package hotkey models the zoom actions, the platform-neutral key names
// they can be bound to, and binding validation. It has no OS dependencies;
// each desktop implementation maps these names onto native key codes.
package hotkey

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Action is a zoom action triggered by a hotkey.
type Action int

const (
	Normal   Action = iota
	CloseUp         // the camera's maximum by default
	Halfway         // an intermediate level, only on cameras whose model defines one
	Tracking        // toggle the camera's AI tracking (cameras that have it)
	Gestures        // toggle the camera's hand gestures (cameras that have them)
)

// Actions lists every action, in menu order: zoom levels in increasing
// order, then camera features.
var Actions = []Action{Normal, Halfway, CloseUp, Tracking, Gestures}

// IsZoom reports whether a sets a zoom level (rather than a camera feature).
func (action Action) IsZoom() bool { return action == Normal || action == Halfway || action == CloseUp }

func (action Action) String() string {
	switch action {
	case Normal:
		return "Normal Zoom"
	case Halfway:
		return "Halfway"
	case CloseUp:
		return "Close-Up"
	case Tracking:
		return "Tracking On/Off"
	case Gestures:
		return "Gestures On/Off"
	}
	return fmt.Sprintf("Action(%d)", int(action))
}

// Key is a binding: a canonical, platform-neutral key name such as "F13",
// or a MIDI trigger such as "MIDI CC 1/32" (see MIDI). An action is bound to
// exactly one of the two.
type Key string

// Cancel is the key that cancels rebinding. It can never be bound.
const Cancel Key = "Escape"

var (
	ErrUnsupportedKey = errors.New("key is not supported")
	ErrDuplicate      = errors.New("key is already bound to the other action")
	ErrUnavailable    = errors.New("key is unavailable")
)

var supported = buildSupported()

// keypadEnter is bindable on macOS only: Windows does not tell the two Enter
// keys apart, and binding Enter there takes both.
const keypadEnter Key = "NumEnter"

var lookup = func() map[string]Key {
	table := make(map[string]Key, len(supported)+1)
	for _, key := range append(Supported(), keypadEnter) {
		table[strings.ToLower(string(key))] = key
	}
	return table
}()

func buildSupported() []Key {
	var keys []Key
	for i := 1; i <= 24; i++ {
		keys = append(keys, Key(fmt.Sprintf("F%d", i)))
	}
	for character := 'A'; character <= 'Z'; character++ {
		keys = append(keys, Key(string(character)))
	}
	for character := '0'; character <= '9'; character++ {
		keys = append(keys, Key(string(character)))
	}
	for character := '0'; character <= '9'; character++ {
		keys = append(keys, Key("Num"+string(character)))
	}
	keys = append(keys,
		"NumMultiply", "NumAdd", "NumSubtract", "NumDecimal", "NumDivide",
		"Space", "Tab", "Enter", "Backspace",
		"Insert", "Delete", "Home", "End", "PageUp", "PageDown",
		"Up", "Down", "Left", "Right",
		"Pause", "ScrollLock", "PrintScreen", "Menu",
		"Minus", "Equals", "LeftBracket", "RightBracket", "Backslash",
		"Semicolon", "Quote", "Backquote", "Comma", "Period", "Slash",
		"VolumeMute", "VolumeDown", "VolumeUp",
		"MediaNext", "MediaPrevious", "MediaStop", "MediaPlayPause",
	)
	return keys
}

// Supported returns the bindable keyboard keys, in a stable order, less the one
// only macOS has (NumEnter).
func Supported() []Key { return append([]Key(nil), supported...) }

// Parse returns the canonical binding for a case-insensitive key name or
// MIDI trigger ("midi cc 1/32", "MIDI Note 10 36").
func Parse(name string) (Key, bool) {
	if trigger, ok := parseMIDI(name); ok {
		return trigger.Key(), true
	}
	key, ok := lookup[strings.ToLower(strings.TrimSpace(name))]
	return key, ok
}

// IsSupported reports whether key is a canonical binding: a keyboard key or a
// MIDI trigger.
func IsSupported(key Key) bool {
	if trigger, ok := parseMIDI(string(key)); ok {
		return trigger.Key() == key
	}
	candidate, ok := lookup[strings.ToLower(string(key))]
	return ok && candidate == key
}

// MIDITrigger is a MIDI message that triggers an action when pressed: a
// Control Change (fires on a non-zero value) or a Note (fires on Note On
// with non-zero velocity).
type MIDITrigger struct {
	Note    bool  // false: Control Change
	Channel uint8 // 1-16
	Number  uint8 // controller or note number, 0-127
}

// Key returns the trigger's canonical binding, e.g. "MIDI CC 1/32".
func (trigger MIDITrigger) Key() Key {
	kind := "CC"
	if trigger.Note {
		kind = "Note"
	}
	return Key(fmt.Sprintf("MIDI %s %d/%d", kind, trigger.Channel, trigger.Number))
}

// MIDI returns the trigger a binding names, if it is a MIDI binding.
func (key Key) MIDI() (MIDITrigger, bool) {
	if trigger, ok := parseMIDI(string(key)); ok && trigger.Key() == key {
		return trigger, true
	}
	return MIDITrigger{}, false
}

// IsMIDI reports whether key is a MIDI binding (not a keyboard key).
func (key Key) IsMIDI() bool { _, ok := key.MIDI(); return ok }

func parseMIDI(text string) (MIDITrigger, bool) {
	fields := strings.Fields(strings.ToLower(strings.ReplaceAll(text, "/", " ")))
	if len(fields) != 4 || fields[0] != "midi" || (fields[1] != "cc" && fields[1] != "note") {
		return MIDITrigger{}, false
	}
	channel, channelError := strconv.Atoi(fields[2])
	number, numberError := strconv.Atoi(fields[3])
	if channelError != nil || numberError != nil || channel < 1 || channel > 16 || number < 0 || number > 127 {
		return MIDITrigger{}, false
	}
	return MIDITrigger{Note: fields[1] == "note", Channel: uint8(channel), Number: uint8(number)}, true
}

// Bindings holds the key for each action.
type Bindings struct {
	Normal   Key
	Halfway  Key
	CloseUp  Key
	Tracking Key
	Gestures Key
}

// DefaultBindings are F13 for normal framing, F14 for close-up, F15 for
// halfway, F16 for tracking and F17 for gestures (in the order they were
// added).
func DefaultBindings() Bindings {
	return Bindings{Normal: "F13", Halfway: "F15", CloseUp: "F14", Tracking: "F16", Gestures: "F17"}
}

// Get returns the key bound to a.
func (bindings Bindings) Get(action Action) Key {
	switch action {
	case CloseUp:
		return bindings.CloseUp
	case Halfway:
		return bindings.Halfway
	case Tracking:
		return bindings.Tracking
	case Gestures:
		return bindings.Gestures
	}
	return bindings.Normal
}

// With returns a copy of the bindings with action bound to key.
func (bindings Bindings) With(action Action, key Key) Bindings {
	switch action {
	case CloseUp:
		bindings.CloseUp = key
	case Halfway:
		bindings.Halfway = key
	case Tracking:
		bindings.Tracking = key
	case Gestures:
		bindings.Gestures = key
	default:
		bindings.Normal = key
	}
	return bindings
}

// Validate checks every key is supported and no key is bound twice.
func (bindings Bindings) Validate() error {
	seen := map[Key]Action{}
	for _, action := range Actions {
		key := bindings.Get(action)
		if !IsSupported(key) {
			return fmt.Errorf("%s: %q: %w", action, key, ErrUnsupportedKey)
		}
		if other, taken := seen[key]; taken {
			return fmt.Errorf("%s is bound to both %s and %s: %w", key, other, action, ErrDuplicate)
		}
		seen[key] = action
	}
	return nil
}

// CheckRebind validates binding action to key given the current bindings.
func CheckRebind(bindings Bindings, action Action, key Key) error {
	if key == Cancel || !IsSupported(key) {
		return fmt.Errorf("%s: %w", key, ErrUnsupportedKey)
	}
	for _, other := range Actions {
		if other != action && bindings.Get(other) == key {
			return fmt.Errorf("%s is already bound to %s: %w", key, other, ErrDuplicate)
		}
	}
	return nil
}
