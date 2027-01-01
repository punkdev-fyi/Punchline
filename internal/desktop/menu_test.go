package desktop

import (
	"strings"
	"testing"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/hotkey"
)

func find(items []Entry, kind CommandKind) []Entry {
	var matching []Entry
	for _, entry := range items {
		if entry.Command.Kind == kind && entry.Kind == KindCommand {
			matching = append(matching, entry)
		}
		matching = append(matching, find(entry.Children, kind)...)
	}
	return matching
}

func base() app.Snapshot {
	info := camera.DeviceInfo{ID: "a", Name: "Logitech StreamCam"}
	return app.Snapshot{
		Cameras:  []app.CameraEntry{{Info: info, Present: true, Selected: true}},
		Selected: info, HasSelection: true,
		Status: app.StatusConnected, Bindings: hotkey.DefaultBindings(), Enabled: true,
	}
}

func TestMenuRequiredItems(t *testing.T) {
	items := BuildMenu(base(), StartupState{Enabled: true, Available: true}, PermissionState{}, MIDIState{})
	if items[1].Text != "Camera: Logitech StreamCam (connected)" {
		t.Errorf("status %q", items[1].Text)
	}
	if toggles := find(items, CommandToggleHotkeys); len(toggles) != 1 || !toggles[0].Checked {
		t.Error("hotkeys toggle")
	}
	entries := find(items, CommandRebind)
	if len(entries) != 2 || !strings.Contains(entries[0].Text, "F13") || !strings.Contains(entries[1].Text, "F14") {
		t.Errorf("rebind items %+v", entries)
	}
	if len(find(items, CommandQuit)) != 1 || len(find(items, CommandToggleStartup)) != 1 {
		t.Error("quit / startup missing")
	}
	if len(find(items, CommandSelectCamera)) != 0 {
		t.Error("chooser shown for a single selected camera")
	}
}

func TestMenuShowsTheCamerasActions(t *testing.T) {
	snapshot := base()
	snapshot.Actions = []app.ActionEntry{{Action: hotkey.Normal, Magnification: 1}, {Action: hotkey.CloseUp, Magnification: 4}}
	entries := find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 2 || entries[0].Text != "Rebind Normal Zoom 1× (F13)…" || entries[1].Text != "Rebind Close-Up 4× (F14)…" {
		t.Fatalf("two-level camera: %+v", entries)
	}

	snapshot.Actions = []app.ActionEntry{
		{Action: hotkey.Normal, Magnification: 1},
		{Action: hotkey.Halfway, Magnification: 2},
		{Action: hotkey.CloseUp, Magnification: 4},
	}
	entries = find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 3 || entries[1].Text != "Rebind Halfway 2× (F15)…" || entries[1].Command.Action != hotkey.Halfway {
		t.Fatalf("three-level camera: %+v", entries)
	}
	snapshot.Actions = append(snapshot.Actions, app.ActionEntry{Action: hotkey.Tracking})
	entries = find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 4 || entries[3].Text != "Rebind Tracking On/Off (F16)…" || entries[3].Command.Action != hotkey.Tracking {
		t.Fatalf("tracking entry: %+v", entries)
	}
	snapshot.Actions = append(snapshot.Actions, app.ActionEntry{Action: hotkey.Gestures})
	entries = find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 5 || entries[4].Text != "Rebind Gestures On/Off (F17)…" {
		t.Fatalf("gestures entry: %+v", entries)
	}
	if hover := Tooltip(snapshot); !strings.Contains(hover, "F13 normal · F15 halfway · F14 close-up · F16 tracking · F17 gestures") || len([]rune(hover)) > 127 {
		t.Error(hover)
	}
}

func TestMenuChooserWithTwoCameras(t *testing.T) {
	snapshot := base()
	snapshot.Cameras = append(snapshot.Cameras, app.CameraEntry{Info: camera.DeviceInfo{ID: "b", Name: "Insta360 Link 2 Pro"}, Present: true})
	choices := find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandSelectCamera)
	if len(choices) != 2 || !choices[0].Checked || choices[1].Checked {
		t.Errorf("%+v", choices)
	}
}

func TestMenuDisconnectedSelection(t *testing.T) {
	snapshot := base()
	snapshot.Status = app.StatusWaiting
	snapshot.Cameras = []app.CameraEntry{
		{Info: camera.DeviceInfo{ID: "b", Name: "Other"}, Present: true},
		{Info: snapshot.Selected, Selected: true},
	}
	items := BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{})
	if !strings.Contains(items[1].Text, "disconnected") {
		t.Error(items[1].Text)
	}
	choices := find(items, CommandSelectCamera)
	if len(choices) != 2 || !choices[1].Disabled || choices[0].Disabled {
		t.Errorf("%+v", choices)
	}
}

func TestMenuWhileRebinding(t *testing.T) {
	snapshot := base()
	snapshot.Rebinding, snapshot.RebindAction = true, hotkey.CloseUp
	entries := find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 1 || !entries[0].Disabled {
		t.Errorf("%+v", entries)
	}
}

func TestPermissionItem(t *testing.T) {
	items := BuildMenu(base(), StartupState{}, PermissionState{Missing: true, Text: "Grant Input Monitoring…"}, MIDIState{})
	if prompts := find(items, CommandOpenPermissions); len(prompts) != 1 {
		t.Fatal("permission item missing")
	}
}

func TestTooltipAndArmed(t *testing.T) {
	snapshot := base()
	if hover := Tooltip(snapshot); !strings.Contains(hover, "F13 normal") || len([]rune(hover)) > 127 {
		t.Error(hover)
	}
	if !Armed(snapshot) {
		t.Error("should be armed")
	}
	snapshot.Enabled = false
	if Armed(snapshot) || !strings.Contains(Tooltip(snapshot), "disabled") {
		t.Error("disabled state")
	}
}

func TestCameraLineForEveryStatus(t *testing.T) {
	snapshot := base()
	cases := []struct {
		status app.Status
		name   string
		detail string
		want   string
	}{
		{app.StatusConnected, "Cam", "", "Camera: Cam (connected)"},
		{app.StatusConnecting, "Cam", "", "Camera: Cam (connecting…)"},
		{app.StatusWaiting, "Cam", "", "Camera: Cam (disconnected)"},
		{app.StatusError, "Cam", "boom", "Camera: Cam (error: boom)"},
		{app.StatusError, "", "no backend", "Camera error: no backend"},
		{app.StatusNoCamera, "", "", "Camera: no supported camera connected"},
		{app.StatusSelectCamera, "", "", "Camera: choose one below"},
		{app.StatusSearching, "", "", "Camera: searching…"},
	}
	for _, example := range cases {
		snapshot.Status, snapshot.Selected.Name, snapshot.Detail = example.status, example.name, example.detail
		if got := CameraLine(snapshot); got != example.want {
			t.Errorf("%v: got %q want %q", example.status, got, example.want)
		}
	}
	snapshot.Status, snapshot.Selected.Name, snapshot.Detail = app.StatusError, "Cam", strings.Repeat("x", 200)
	if got := []rune(CameraLine(snapshot)); len(got) > 80 || got[len(got)-2] != '…' {
		t.Errorf("long error not truncated: %q", string(got))
	}
}

func TestMenuHotkeyProblemAndUnavailableStartup(t *testing.T) {
	snapshot := base()
	snapshot.HotkeyProblem = "F14 is held by another application"
	items := BuildMenu(snapshot, StartupState{Available: false, Note: "unavailable from a temporary build"}, PermissionState{}, MIDIState{})
	found := false
	for _, entry := range items {
		found = found || strings.HasPrefix(entry.Text, "Hotkey problem: F14")
	}
	if !found {
		t.Error("hotkey problem not shown")
	}
	toggles := find(items, CommandToggleStartup)
	if len(toggles) != 1 || !toggles[0].Disabled || !strings.Contains(toggles[0].Text, "temporary build") {
		t.Errorf("%+v", toggles)
	}
	if Armed(snapshot) {
		t.Error("armed despite a hotkey problem")
	}
}

func TestMenuBeforeCoreReportsLevels(t *testing.T) {
	snapshot := base()
	snapshot.Actions = nil // e.g. a snapshot taken before the first scan
	entries := find(BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}), CommandRebind)
	if len(entries) != 2 || entries[0].Text != "Rebind Normal Zoom (F13)…" {
		t.Fatalf("%+v", entries)
	}
	if magnificationText(1.5) != " 1.5×" || magnificationText(0) != "" {
		t.Error("magText")
	}
}

// The hover text says in words what the icon shows, and never cuts a binding off
// without saying so (DCU-028).
func TestHoverTextIsNeverCutShort(t *testing.T) {
	snapshot := base()
	snapshot.Selected.Name = "Insta360 Link 2 Pro"
	snapshot.Actions = []app.ActionEntry{{Action: hotkey.Normal}, {Action: hotkey.Halfway}, {Action: hotkey.CloseUp}, {Action: hotkey.Tracking}, {Action: hotkey.Gestures}}
	snapshot.Bindings = snapshot.Bindings.With(hotkey.Normal, "MIDI CC 1/32").With(hotkey.Halfway, "MIDI CC 1/36").With(hotkey.CloseUp, "MIDI CC 1/33")
	if full := hoverText(snapshot, 0); !strings.HasSuffix(full, "F16 tracking · F17 gestures") {
		t.Errorf("without a limit:\n%s", full)
	}
	if limited := Tooltip(snapshot); len([]rune(limited)) > 127 || strings.Contains(limited, "…") || !strings.Contains(limited, "see the menu") {
		t.Errorf("within 127:\n%s", limited)
	}
	snapshot.HotkeyProblem = "F16 is held by another application"
	for _, text := range []string{hoverText(snapshot, 0), Tooltip(snapshot)} {
		if !strings.Contains(text, "hotkey could not be registered") {
			t.Errorf("hotkey problem missing:\n%s", text)
		}
	}
}

func TestCameraLineNamesUnsupportedCameras(t *testing.T) {
	snapshot := app.Snapshot{Status: app.StatusNoCamera, Unsupported: []string{"Other Webcam"}}
	if line := CameraLine(snapshot); line != "Camera: none supported (found Other Webcam)" {
		t.Error(line)
	}
}
