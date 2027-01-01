//go:build darwin

package desktop

// Start at login: a per-user LaunchAgent, the same file the install script
// writes. Deleting it is enough to stop the next login launch; the running
// instance is never booted out from here (that would kill this process).

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/thescottbot/punchline/internal/product"
)

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", product.BundleID+".plist"), nil
}

// systemRefusesLogin reports whether the user has turned the launch agent off
// under Login Items in System Settings. The file stays in place when they do, so
// its presence alone does not mean it starts at login. Tests replace this,
// because only a person can change that switch.
var systemRefusesLogin = loginItemRefused

func startupState(executable string) StartupState {
	state := StartupState{Available: true}
	if isTemporary(executable) {
		state.Available, state.Note = false, "unavailable from a temporary build"
	}
	if path, err := launchAgentPath(); err == nil {
		if _, err := os.Stat(path); err == nil {
			if systemRefusesLogin(path) {
				state.Refused = true
				if state.Note == "" {
					state.Note = "turned off in System Settings"
				}
			} else {
				state.Enabled = true
			}
		}
	}
	return state
}

// toggleStartup turns start at login on or off and returns the state that
// results. While System Settings refuses it nothing is changed: only the user
// can allow it again, and the launch agent is what System Settings lists.
func toggleStartup(executable string) (StartupState, error) {
	state := startupState(executable)
	if state.Refused {
		return state, nil
	}
	if err := setStartup(executable, !state.Enabled); err != nil {
		return state, err
	}
	return startupState(executable), nil
}

func setStartup(executable string, on bool) error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if isTemporary(executable) {
		return errors.New("refusing to register a temporary build for startup")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, launchAgentPlist(executable), 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// launchAgentPlist must stay in step with scripts/macos/punchline.sh.
func launchAgentPlist(executable string) []byte {
	var escaped bytes.Buffer
	xml.EscapeText(&escaped, []byte(executable))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + product.BundleID + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + escaped.String() + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>LimitLoadToSessionType</key>
	<string>Aqua</string>
</dict>
</plist>
`)
}

// isTemporary reports whether executable lives somewhere that will be deleted, such
// as a `go run` build folder. Startup must never point there.
func isTemporary(executable string) bool {
	// Compare both the literal and the symlink-resolved forms: /tmp is a
	// link to /private/tmp, and a path that no longer exists can't be
	// resolved.
	forms := func(path string) []string {
		paths := []string{filepath.Clean(path)}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			paths = append(paths, filepath.Clean(resolved))
		}
		return paths
	}
	for _, form := range forms(executable) {
		if strings.Contains(form, "/go-build") {
			return true
		}
		for _, dir := range []string{os.TempDir(), "/tmp", "/private/tmp", "/var/tmp"} {
			for _, folder := range forms(dir) {
				if strings.HasPrefix(form, folder+"/") {
					return true
				}
			}
		}
	}
	return false
}
