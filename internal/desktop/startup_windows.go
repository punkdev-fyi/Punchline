//go:build windows

package desktop

// Start at login: the per-user Run key, the same value the install script
// writes. Task Manager's Startup tab records "disabled" in StartupApproved;
// its first byte is even when enabled and odd when disabled (observed
// behaviour, undocumented). Enabling here clears that override.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/thescottbot/punchline/internal/product"
)

const (
	runKeyPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKeyPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func startupState(executable string) StartupState {
	state := StartupState{Available: true}
	if isTemporary(executable) {
		state.Available, state.Note = false, "unavailable from a temporary build"
	}
	registryKey, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return state
	}
	defer registryKey.Close()
	if _, _, err := registryKey.GetStringValue(product.ShortName); err != nil {
		return state
	}
	state.Enabled = !approvedDisabled()
	return state
}

func approvedDisabled() bool {
	registryKey, err := registry.OpenKey(registry.CURRENT_USER, approvedKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer registryKey.Close()
	content, _, err := registryKey.GetBinaryValue(product.ShortName)
	return err == nil && len(content) > 0 && content[0]&1 == 1
}

func setStartup(executable string, on bool) error {
	if on && isTemporary(executable) {
		return errors.New("refusing to register a temporary build for startup")
	}
	if approvedKey, err := registry.OpenKey(registry.CURRENT_USER, approvedKeyPath, registry.SET_VALUE); err == nil {
		approvedKey.DeleteValue(product.ShortName)
		approvedKey.Close()
	}
	registryKey, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer registryKey.Close()
	if on {
		return registryKey.SetStringValue(product.ShortName, `"`+executable+`"`)
	}
	if err := registryKey.DeleteValue(product.ShortName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// isTemporary reports whether executable lives somewhere that will be deleted, such
// as a `go run` build folder. Startup must never point there.
func isTemporary(executable string) bool {
	lower := strings.ToLower(filepath.Clean(executable))
	temporary := strings.ToLower(filepath.Clean(os.TempDir())) + `\`
	return strings.HasPrefix(lower, temporary) || strings.Contains(lower, `\go-build`)
}
