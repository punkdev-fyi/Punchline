package desktop

import (
	"strings"
	"testing"

	"github.com/thescottbot/punchline/internal/app"
)

// Every state that mutes the icon must be told in words, whatever the camera is
// called, because the muted colours are too faint to rely on.
func TestMutedIconIsExplainedInWords(t *testing.T) {
	statuses := map[app.Status]string{
		app.StatusSearching:    "searching for a camera",
		app.StatusNoCamera:     "no supported camera",
		app.StatusSelectCamera: "no camera chosen",
		app.StatusWaiting:      "camera disconnected",
		app.StatusConnecting:   "camera connecting",
		app.StatusConnected:    "",
		app.StatusError:        "camera error",
	}
	for status, cameraReason := range statuses {
		for _, enabled := range []bool{true, false} {
			for _, hotkeyProblem := range []string{"", "F14 is held by another application"} {
				for _, name := range []string{"", "Cam", strings.Repeat("Long Camera Name ", 12)} {
					snapshot := base()
					snapshot.Status, snapshot.Enabled, snapshot.HotkeyProblem = status, enabled, hotkeyProblem
					snapshot.Selected.Name, snapshot.Detail = name, strings.Repeat("detail ", 30)
					var reasons []string
					if !enabled {
						reasons = append(reasons, "hotkeys are disabled")
					}
					if cameraReason != "" {
						reasons = append(reasons, cameraReason)
					}
					if hotkeyProblem != "" {
						reasons = append(reasons, "a hotkey could not be registered")
					}
					if Armed(snapshot) != (len(reasons) == 0) {
						t.Fatalf("%v, enabled %v, problem %q: armed is %v", status, enabled, hotkeyProblem, Armed(snapshot))
					}
					menu := ""
					for _, entry := range BuildMenu(snapshot, StartupState{}, PermissionState{}, MIDIState{}) {
						menu += entry.Text + "\n"
					}
					windows := Tooltip(snapshot)
					if length := len([]rune(windows)); length > 127 {
						t.Errorf("Windows hover text has %d characters:\n%s", length, windows)
					}
					for place, text := range map[string]string{"menu": menu, "macOS hover": hoverText(snapshot, 0), "Windows hover": windows} {
						if len(reasons) == 0 {
							if strings.Contains(text, "Icon muted") {
								t.Errorf("%s says muted when it is not:\n%s", place, text)
							}
							continue
						}
						if expected := "Icon muted: " + strings.Join(reasons, ", ") + "\n"; !strings.Contains(text+"\n", expected) {
							t.Errorf("%s lacks %q:\n%s", place, expected, text)
						}
					}
				}
			}
		}
	}
}
