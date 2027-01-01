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

func startupState(exe string) StartupState {
	st := StartupState{Available: true}
	if isTemporary(exe) {
		st.Available, st.Note = false, "unavailable from a temporary build"
	}
	if p, err := launchAgentPath(); err == nil {
		if _, err := os.Stat(p); err == nil {
			if systemRefusesLogin(p) {
				st.Refused = true
				if st.Note == "" {
					st.Note = "turned off in System Settings"
				}
			} else {
				st.Enabled = true
			}
		}
	}
	return st
}

// toggleStartup turns start at login on or off and returns the state that
// results. While System Settings refuses it nothing is changed: only the user
// can allow it again, and the launch agent is what System Settings lists.
func toggleStartup(exe string) (StartupState, error) {
	state := startupState(exe)
	if state.Refused {
		return state, nil
	}
	if err := setStartup(exe, !state.Enabled); err != nil {
		return state, err
	}
	return startupState(exe), nil
}

func setStartup(exe string, on bool) error {
	p, err := launchAgentPath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if isTemporary(exe) {
		return errors.New("refusing to register a temporary build for startup")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, launchAgentPlist(exe), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// launchAgentPlist must stay in step with scripts/macos/punchline.sh.
func launchAgentPlist(exe string) []byte {
	var esc bytes.Buffer
	xml.EscapeText(&esc, []byte(exe))
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + product.BundleID + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + esc.String() + `</string>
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

// isTemporary reports whether exe lives somewhere that will be deleted, such
// as a `go run` build folder. Startup must never point there.
func isTemporary(exe string) bool {
	// Compare both the literal and the symlink-resolved forms: /tmp is a
	// link to /private/tmp, and a path that no longer exists can't be
	// resolved.
	forms := func(p string) []string {
		out := []string{filepath.Clean(p)}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			out = append(out, filepath.Clean(r))
		}
		return out
	}
	for _, e := range forms(exe) {
		if strings.Contains(e, "/go-build") {
			return true
		}
		for _, dir := range []string{os.TempDir(), "/tmp", "/private/tmp", "/var/tmp"} {
			for _, d := range forms(dir) {
				if strings.HasPrefix(e, d+"/") {
					return true
				}
			}
		}
	}
	return false
}
