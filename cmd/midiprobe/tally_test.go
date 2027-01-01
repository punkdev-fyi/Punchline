package main

import (
	"strings"
	"testing"

	"github.com/thescottbot/punchline/internal/midi"
)

func event(source string, status, first, second byte) midi.Event {
	return midi.Event{Source: midi.Source{Name: source}, Message: midi.Decode(status, first, second)}
}

func TestTally(t *testing.T) {
	seen := newTally()
	seen.add(event("Pads", 0xb0, 3, 127)) // pad press
	seen.add(event("Pads", 0xb0, 3, 0))   // pad release
	seen.add(event("Pads", 0xb0, 3, 127))
	seen.add(event("Pads", 0x99, 36, 100)) // note on
	seen.add(event("Pads", 0x89, 36, 0))   // note off: same control
	seen.add(event("Pads", 0x99, 36, 0))   // velocity-0 note on: release
	seen.add(event("Pads", 0xf8, 0, 0))    // clock: ignored
	summary := seen.String()
	if len(seen.order) != 2 {
		t.Fatalf("controls %v", seen.order)
	}
	if counted := seen.byControl[seen.order[0]]; counted.presses != 2 || counted.releases != 1 || len(counted.values) != 2 {
		t.Fatalf("CC counts %+v", counted)
	}
	if counted := seen.byControl[seen.order[1]]; counted.presses != 1 || counted.releases != 2 {
		t.Fatalf("note counts %+v", counted)
	}
	for _, want := range []string{"CC    ch 1  #3", "values [0 127]", "note  ch 10 note 36"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
	if newTally().String() != "no channel messages received\n" {
		t.Error("empty summary")
	}
}
