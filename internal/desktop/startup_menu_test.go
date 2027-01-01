package desktop

import "testing"

func TestMenuSaysWhyStartAtLoginIsOff(t *testing.T) {
	state := StartupState{Available: true, Refused: true, Note: "turned off in System Settings"}
	entries := find(BuildMenu(base(), state, PermissionState{}, MIDIState{}), CommandToggleStartup)
	if len(entries) != 1 {
		t.Fatalf("%d Start at Login entries", len(entries))
	}
	entry := entries[0]
	if entry.Text != "Start at Login (turned off in System Settings)" || entry.Checked || entry.Disabled {
		t.Fatalf("%+v", entry)
	}
}

func TestLoginStatusInWords(t *testing.T) {
	for expected, state := range map[string]StartupState{
		"enabled":                       {Available: true, Enabled: true},
		"disabled":                      {Available: true},
		"turned off in System Settings": {Available: true, Refused: true, Note: "turned off in System Settings"},
	} {
		if words := state.String(); words != expected {
			t.Errorf("%+v: %q, want %q", state, words, expected)
		}
	}
}
