package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/midi"
)

func midiEvent(status, first, second byte) midi.Event {
	return midi.Event{Message: midi.Decode(status, first, second)}
}

func TestMIDIBindingAndCapturable(t *testing.T) {
	cases := []struct {
		event   midi.Event
		key     hotkey.Key
		ok, cap bool
	}{
		{midiEvent(0xb0, 32, 127), "MIDI CC 1/32", true, true}, // RØDECaster pad press
		{midiEvent(0xb0, 32, 0), "MIDI CC 1/32", true, false},  // its release
		{midiEvent(0xb5, 15, 4), "MIDI CC 6/15", true, false},  // the knob seen in the probe
		{midiEvent(0x99, 36, 100), "MIDI Note 10/36", true, true},
		{midiEvent(0x89, 36, 0), "MIDI Note 10/36", true, false},
		{midiEvent(0xc0, 1, 0), "", false, false},
		{midiEvent(0xf8, 0, 0), "", false, false},
	}
	for _, candidate := range cases {
		bound, ok := midiBinding(candidate.event.Message)
		if bound != candidate.key || ok != candidate.ok || midiCapturable(candidate.event.Message) != candidate.cap {
			t.Errorf("%v: got %q %v cap %v", candidate.event.Message, bound, ok, midiCapturable(candidate.event.Message))
		}
	}
}

// The router against a real core: presses zoom, a rebind captures a pad but
// not a knob, releases do nothing.
func TestMIDIRouter(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.midi = true
	bench.camera.Add("a", "Cam", 4)
	bench.core.Rescan()
	var queued []func()
	router := midiRouter{
		core:   bench.core,
		onUI:   func(action func()) { queued = append(queued, action) },
		rebind: func(key hotkey.Key) { bench.rebind.Captured(key, true, 0) },
	}
	runUI := func() {
		for _, action := range queued {
			action()
		}
		queued = nil
	}

	// Bind Close-Up to a pad. A knob turned while the prompt is up is ignored.
	bench.rebind.Start(hotkey.CloseUp)
	if event := bench.prompts.last(); !strings.Contains(event.text, "key or MIDI pad") {
		t.Fatalf("prompt %q", event.text)
	}
	router.Event(midiEvent(0xb5, 15, 4))
	router.Event(midiEvent(0xb0, 32, 0)) // a release
	if len(queued) != 0 {
		t.Fatal("knob or release handed to the rebind")
	}
	router.Event(midiEvent(0xb0, 32, 127))
	runUI()
	if event := bench.prompts.last(); event.title != "Rebound" || event.text != "Close-Up is now MIDI CC 1/32." {
		t.Fatalf("%+v", event)
	}
	if _, ok := bench.table.entries[hotkey.CloseUp]; ok {
		t.Fatal("close-up hot key still registered")
	}

	// Now the pad zooms, straight through the core (no UI hop).
	waitFor(t, func() bool { return len(bench.camera.Calls("a")) >= 1 })
	before := len(bench.camera.Calls("a"))
	router.Event(midiEvent(0xb0, 32, 127))
	if len(queued) != 0 {
		t.Fatal("press went through the UI thread")
	}
	waitFor(t, func() bool {
		commands := bench.camera.Calls("a")
		return len(commands) == before+1 && commands[len(commands)-1] == 4
	})
	router.Event(midiEvent(0xb0, 32, 0))   // release: nothing
	router.Event(midiEvent(0xb0, 33, 127)) // unbound pad: nothing
	time.Sleep(20 * time.Millisecond)
	if len(bench.camera.Calls("a")) != before+1 {
		t.Fatal("release or unbound pad zoomed")
	}

	// Binding a second action to the same pad is refused.
	bench.rebind.Start(hotkey.Normal)
	router.Event(midiEvent(0xb0, 32, 127))
	runUI()
	if event := bench.prompts.last(); event.title != "Rebind failed" {
		t.Fatalf("%+v", event)
	}
}

func TestMIDILine(t *testing.T) {
	keys := hotkey.DefaultBindings()
	pad := keys.With(hotkey.CloseUp, "MIDI CC 1/32")
	cases := []struct {
		bindings hotkey.Bindings
		state    MIDIState
		want     string
	}{
		{keys, MIDIState{}, ""},
		{pad, MIDIState{}, "MIDI: not available on this platform yet"},
		{keys, MIDIState{Supported: true}, ""},
		{pad, MIDIState{Supported: true}, "MIDI: no input connected"},
		{keys, MIDIState{Supported: true, Sources: []string{"RODECaster Pro II"}}, "MIDI: RODECaster Pro II"},
		{pad, MIDIState{Supported: true, Fault: "OSStatus -1"}, "MIDI error: OSStatus -1"},
	}
	for _, example := range cases {
		if got := midiLine(example.bindings, example.state); got != example.want {
			t.Errorf("%+v %+v: got %q want %q", example.bindings, example.state, got, example.want)
		}
	}
	snapshot := base()
	snapshot.Bindings = pad
	items := BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{Supported: true, Sources: []string{"RODECaster Pro II"}})
	if items[2].Text != "MIDI: RODECaster Pro II" {
		t.Errorf("menu line %q", items[2].Text)
	}
	if entries := find(items, CommandRebind); !strings.Contains(entries[len(entries)-1].Text, "(MIDI CC 1/32)") {
		t.Errorf("%+v", entries)
	}
}
