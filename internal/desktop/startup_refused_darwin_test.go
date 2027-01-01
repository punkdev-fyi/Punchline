//go:build darwin

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const installedExecutable = "/Users/someone/Applications/Punchline.app/Contents/MacOS/punchline"

// pretendSystemRefusesLogin stands in for the switch in System Settings, which
// only a person can change.
func pretendSystemRefusesLogin(t *testing.T, refused bool) {
	t.Helper()
	original := systemRefusesLogin
	t.Cleanup(func() { systemRefusesLogin = original })
	systemRefusesLogin = func(string) bool { return refused }
}

func TestStartAtLoginShowsOffWhenTheSystemRefusesIt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pretendSystemRefusesLogin(t, true)
	if err := setStartup(installedExecutable, true); err != nil {
		t.Fatal(err)
	}
	state := startupState(installedExecutable)
	if state.Enabled || !state.Available || !state.Refused || state.Note != "turned off in System Settings" {
		t.Fatalf("turned off in System Settings, but reported as %+v", state)
	}
	pretendSystemRefusesLogin(t, false)
	if state := startupState(installedExecutable); !state.Enabled || state.Refused || state.Note != "" {
		t.Fatalf("allowed again, but reported as %+v", state)
	}
}

// Without a launch agent there is nothing for the system to refuse.
func TestStartAtLoginIsPlainlyOffWithoutALaunchAgent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	pretendSystemRefusesLogin(t, true)
	if state := startupState(installedExecutable); state.Enabled || state.Refused || state.Note != "" {
		t.Fatalf("no launch agent, but reported as %+v", state)
	}
}

// The real system call must answer for a file it has never seen.
func TestSystemDoesNotRefuseAnUnknownLaunchAgent(t *testing.T) {
	if systemRefusesLogin(filepath.Join(t.TempDir(), "unknown.plist")) {
		t.Fatal("an unknown launch agent is reported as turned off")
	}
}

// scriptOutput runs the install script in a throwaway home folder whose
// installed application answers -login-status as given.
func scriptOutput(t *testing.T, action, answer string) string {
	t.Helper()
	home := t.TempDir()
	executable := filepath.Join(home, "Applications", "Punchline.app", "Contents", "MacOS", "punchline")
	agent := filepath.Join(home, "Library", "LaunchAgents", "com.thescottbot.punchline.plist")
	for path, content := range map[string]string{executable: "#!/bin/sh\n" + answer + "\n", agent: "<plist/>"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command("bash", "../../scripts/macos/punchline.sh", action)
	command.Env = append(os.Environ(), "HOME="+home)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	return string(output)
}

func TestScriptStatusReportsWhatTheSystemAllows(t *testing.T) {
	for answer, expected := range map[string]string{
		`[ "$1" = -login-status ] && echo "turned off in System Settings"`: "start at login:   turned off in System Settings",
		`[ "$1" = -login-status ] && echo enabled`:                         "start at login:   enabled",
		"exit 2": "start at login:   enabled", // a copy from before the option existed
	} {
		if output := scriptOutput(t, "status", answer); !strings.Contains(output, expected) {
			t.Errorf("answer %q: want %q in\n%s", answer, expected, output)
		}
	}
}

func TestScriptSaysWhenTurningOnIsNotEnough(t *testing.T) {
	output := scriptOutput(t, "enable-startup", `echo "turned off in System Settings"`)
	if !strings.Contains(output, "turn Punchline on under Login Items") {
		t.Fatalf("no word of System Settings in\n%s", output)
	}
}

// Choosing the entry again must not remove the launch agent, or the way back
// through System Settings would disappear.
func TestChoosingARefusedEntryKeepsTheLaunchAgent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if state, err := toggleStartup(installedExecutable); err != nil || !state.Enabled {
		t.Fatalf("turning on: %+v, %v", state, err)
	}
	pretendSystemRefusesLogin(t, true)
	if state, err := toggleStartup(installedExecutable); err != nil || !state.Refused {
		t.Fatalf("while refused: %+v, %v", state, err)
	}
	pretendSystemRefusesLogin(t, false)
	if state, err := toggleStartup(installedExecutable); err != nil || state.Enabled {
		t.Fatalf("turning off: %+v, %v", state, err)
	}
}
