package desktop

import (
	"errors"
	"strings"
	"testing"

	"github.com/thescottbot/punchline/internal/midi"
)

// A failed start is seen by the user, not only by a terminal (DCU-012).
func TestStartFailureSaysWhatHappened(t *testing.T) {
	title, text := startFailureText(errors.New("mkdir: permission denied"))
	if title != "Punchline could not start" || !strings.Contains(text, "permission denied") {
		t.Errorf("%q %q", title, text)
	}
}

// A notice given before the tray icon exists waits for it (DCU-029).
func TestNoticeWaitsForTheTray(t *testing.T) {
	var holder noticeHolder
	early := notice{title: "Settings", text: "normalZoom: out of range", warning: true}
	if holder.showNow(early, false) {
		t.Error("shown with no tray icon")
	}
	if waiting, held := holder.release(); !held || waiting != early {
		t.Errorf("released %+v, held %v", waiting, held)
	}
	if _, held := holder.release(); held {
		t.Error("released twice")
	}
	if !holder.showNow(early, true) {
		t.Error("held although the tray icon is there")
	}
}

func TestMIDIInputNamesSayWhichFailed(t *testing.T) {
	names := midiInputNames([]midi.Source{{Name: "Pads"}, {Name: "Keys", Fault: "OSStatus -10844"}})
	if strings.Join(names, "|") != "Pads|Keys (could not connect: OSStatus -10844)" {
		t.Errorf("%q", names)
	}
}
