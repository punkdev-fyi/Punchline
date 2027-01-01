//go:build !windows && !darwin

package desktop

import (
	"errors"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/hotkey"
)

// ErrUnsupportedPlatform: the macOS menu bar shell is not yet implemented.
var ErrUnsupportedPlatform = errors.New("desktop: not yet implemented on this platform")

// Shell is a placeholder until the macOS implementation lands.
type Shell struct{}

func New(config Config) (*Shell, error)       { return nil, ErrUnsupportedPlatform }
func (shell *Shell) Registrar() app.Registrar { return noRegistrar{} }
func (shell *Shell) Changed()                 {}
func (shell *Shell) RunUntilQuit(core *app.Core, notices []string) error {
	return ErrUnsupportedPlatform
}
func RequestQuit() bool                { return false }
func ReportStartFailure(failure error) {}

func startupState(executable string) StartupState { return StartupState{} }

type noRegistrar struct{}

func (noRegistrar) Register(hotkey.Action, hotkey.Key) error { return ErrUnsupportedPlatform }
func (noRegistrar) Unregister(hotkey.Action)                 {}
