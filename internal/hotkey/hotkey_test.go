package hotkey

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	for input, want := range map[string]Key{"f13": "F13", " F24 ": "F24", "a": "A", "num5": "Num5", "pageup": "PageUp"} {
		got, ok := Parse(input)
		if !ok || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", input, got, ok, want)
		}
	}
	for _, input := range []string{"", "F25", "Escape", "Shift", "Ctrl+F13"} {
		if _, ok := Parse(input); ok {
			t.Errorf("Parse(%q) accepted", input)
		}
	}
}

func TestExtendedFunctionKeysSupported(t *testing.T) {
	for _, key := range []Key{"F13", "F14", "F15", "F16", "F17", "F18", "F19", "F20", "F21", "F22", "F23", "F24"} {
		if !IsSupported(key) {
			t.Errorf("%s unsupported", key)
		}
	}
	if IsSupported("f13") {
		t.Error("non-canonical name accepted by IsSupported")
	}
}

func TestBindingsValidate(t *testing.T) {
	if err := DefaultBindings().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Bindings{Normal: "F13", Halfway: "F15", CloseUp: "F13", Tracking: "F16", Gestures: "F17"}).Validate(); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	if err := (Bindings{Normal: "F13", Halfway: "F14", CloseUp: "F14", Tracking: "F16", Gestures: "F17"}).Validate(); !errors.Is(err, ErrDuplicate) {
		t.Errorf("halfway duplicate: %v", err)
	}
	if err := (Bindings{Normal: "F13", Halfway: "F15", CloseUp: "F14", Tracking: "F13", Gestures: "F17"}).Validate(); !errors.Is(err, ErrDuplicate) {
		t.Errorf("tracking duplicate: %v", err)
	}
	if err := (Bindings{Normal: "F13", Halfway: "F15", CloseUp: "Nope", Tracking: "F16", Gestures: "F17"}).Validate(); !errors.Is(err, ErrUnsupportedKey) {
		t.Errorf("unsupported: %v", err)
	}
}

func TestCheckRebind(t *testing.T) {
	bindings := DefaultBindings()
	if err := CheckRebind(bindings, CloseUp, "F13"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	if err := CheckRebind(bindings, CloseUp, Cancel); !errors.Is(err, ErrUnsupportedKey) {
		t.Errorf("escape: %v", err)
	}
	if err := CheckRebind(bindings, CloseUp, "F14"); err != nil {
		t.Errorf("same key: %v", err)
	}
	if err := CheckRebind(bindings, CloseUp, "Z"); err != nil {
		t.Errorf("letter: %v", err)
	}
	if err := CheckRebind(bindings, Normal, "F15"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("halfway key: %v", err)
	}
	if err := CheckRebind(bindings, Halfway, "F14"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("halfway onto close-up: %v", err)
	}
}

func TestMIDIBindings(t *testing.T) {
	for input, want := range map[string]Key{
		"midi cc 1/32": "MIDI CC 1/32", " MIDI CC 16 127 ": "MIDI CC 16/127", "midi note 10/36": "MIDI Note 10/36",
	} {
		got, ok := Parse(input)
		if !ok || got != want || !IsSupported(got) || !got.IsMIDI() {
			t.Errorf("Parse(%q) = %q, %v", input, got, ok)
		}
	}
	for _, input := range []string{"midi cc 0/1", "midi cc 17/1", "midi cc 1/128", "midi pc 1/2", "midi cc 1", "midi cc a/b"} {
		if _, ok := Parse(input); ok {
			t.Errorf("Parse(%q) accepted", input)
		}
	}
	if IsSupported("midi cc 1/32") {
		t.Error("non-canonical MIDI accepted by IsSupported")
	}
	if trigger, ok := Key("MIDI CC 1/32").MIDI(); !ok || trigger != (MIDITrigger{Channel: 1, Number: 32}) {
		t.Errorf("%+v %v", trigger, ok)
	}
	if Key("F13").IsMIDI() {
		t.Error("F13 is not MIDI")
	}
	bindings := DefaultBindings().With(CloseUp, "MIDI CC 1/32")
	if err := bindings.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := CheckRebind(bindings, Normal, "MIDI CC 1/32"); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate MIDI: %v", err)
	}
	if err := CheckRebind(bindings, Normal, "MIDI CC 1/33"); err != nil {
		t.Errorf("free MIDI: %v", err)
	}
}

func TestIsZoom(t *testing.T) {
	for action, want := range map[Action]bool{Normal: true, Halfway: true, CloseUp: true, Tracking: false, Gestures: false} {
		if action.IsZoom() != want {
			t.Errorf("%s: IsZoom %v", action, action.IsZoom())
		}
	}
	if Gestures.String() != "Gestures On/Off" || DefaultBindings().Gestures != "F17" {
		t.Error("gestures")
	}
}
