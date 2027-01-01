package desktop

// Platform-neutral rebinding flow and hotkey bookkeeping shared by the
// Windows and macOS shells. The shells supply only the native parts (how a
// key is captured, how a message is shown, how a hot key is registered), so
// the behaviour is the same on both platforms and testable without either.

import (
	"fmt"
	"log"
	"time"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/hotkey"
)

const captureTimeout = 15 * time.Second

// shellCore is the part of *app.Core the shells drive.
type shellCore interface {
	Press(hotkey.Action)
	BeginRebind(hotkey.Action)
	CancelRebind()
	CompleteRebind(hotkey.Key) error
	Snapshot() app.Snapshot
}

// rebindUI is a platform's native half of rebinding. All calls happen on
// the UI thread.
type rebindUI interface {
	// Prompt starts capturing the next key and shows text. An error means
	// capture could not start (nothing has changed).
	Prompt(title, text string) error
	// Result ends capture and shows the outcome.
	Result(title, text string, warn bool)
	// After runs action on the UI thread after delay.
	After(delay time.Duration, action func())
}

// rebinder runs one rebind at a time: prompt, capture, validate through the
// core (which registers before persisting), report, with Esc, a timeout and
// an external abort as ways out. Call only on the UI thread.
type rebinder struct {
	core       shellCore
	prompts    rebindUI
	log        *log.Logger
	midi       bool // MIDI presses can be captured too (mentioned in the prompt)
	active     bool
	action     hotkey.Action
	generation int // distinguishes rebinds so a stale timeout is ignored
}

func (rebind *rebinder) Active() bool { return rebind.active }

// Start begins rebinding a. It does nothing while a rebind is in progress.
func (rebind *rebinder) Start(action hotkey.Action) {
	if rebind.active {
		return
	}
	current := rebind.core.Snapshot().Bindings.Get(action)
	what := "key"
	if rebind.midi {
		what = "key or MIDI pad"
	}
	if err := rebind.prompts.Prompt("Rebind "+action.String(),
		fmt.Sprintf("Press the new %s for %s (currently %s).\nEsc cancels.", what, action, current)); err != nil {
		rebind.prompts.Result("Rebind failed", "Could not capture the keyboard: "+err.Error(), true)
		rebind.log.Printf("rebind %s: capture failed: %v", action, err)
		return
	}
	rebind.active, rebind.action = true, action
	rebind.generation++
	generation := rebind.generation
	rebind.core.BeginRebind(action)
	rebind.prompts.After(captureTimeout, func() {
		if rebind.active && rebind.generation == generation {
			rebind.core.CancelRebind()
			rebind.finish("Rebind cancelled", "No key was pressed. Bindings are unchanged.", false)
		}
	})
}

// Captured handles the captured key: hotkey.Cancel (Esc) cancels; ok=false
// means the platform has no name for the key (code is shown).
func (rebind *rebinder) Captured(key hotkey.Key, ok bool, code uint32) {
	if !rebind.active {
		return
	}
	action := rebind.action
	old := rebind.core.Snapshot().Bindings.Get(action)
	switch {
	case ok && key == hotkey.Cancel:
		rebind.core.CancelRebind()
		rebind.finish("Rebind cancelled", fmt.Sprintf("%s stays on %s.", action, old), false)
	case !ok:
		rebind.core.CancelRebind()
		rebind.finish("Key not supported", fmt.Sprintf("That key (code 0x%02X) can't be bound. %s stays on %s.", code, action, old), true)
	default:
		if err := rebind.core.CompleteRebind(key); err != nil {
			rebind.finish("Rebind failed", fmt.Sprintf("%v.\n%s stays on %s.", err, action, old), true)
			return
		}
		if problem := rebind.core.Snapshot().SaveProblem; problem != "" {
			rebind.finish("Rebound, not saved", fmt.Sprintf("%s is now %s, but it was not saved and will be lost on quitting: %s.", action, key, problem), true)
			return
		}
		rebind.finish("Rebound", fmt.Sprintf("%s is now %s.", action, key), false)
	}
}

// Abort cancels an in-progress rebind without a message (the capture UI went
// away: panel closed, focus lost, shutdown). It reports whether one was
// active; the caller tears down its own UI.
func (rebind *rebinder) Abort(why string) bool {
	if !rebind.active {
		return false
	}
	rebind.active = false
	rebind.core.CancelRebind()
	rebind.log.Printf("rebind %s: cancelled (%s)", rebind.action, why)
	return true
}

func (rebind *rebinder) finish(title, text string, warn bool) {
	rebind.active = false
	rebind.log.Printf("rebind %s: %s: %s", rebind.action, title, text)
	rebind.prompts.Result(title, text, warn)
}

// nativeHotkeys registers one OS hot key per call. register returns a handle
// passed back to unregister, or an error wrapping hotkey.ErrUnsupportedKey or
// hotkey.ErrUnavailable.
type nativeHotkeys interface {
	register(key hotkey.Key, id uint32) (registration any, err error)
	unregister(registration any)
}

type hotkeyEntry struct {
	id           uint32
	registration any
	action       hotkey.Action
	key          hotkey.Key
}

// hotkeyTable implements app.Registrar over a platform's native hot keys:
// a fresh ID per registration so the replacement is registered before the old
// one is released, and on failure the old one stays. Use on the UI thread.
type hotkeyTable struct {
	native  nativeHotkeys
	maxID   uint32
	next    uint32
	entries map[hotkey.Action]hotkeyEntry
	byID    map[uint32]hotkeyEntry
}

func newHotkeyTable(native nativeHotkeys, maxID uint32) *hotkeyTable {
	return &hotkeyTable{native: native, maxID: maxID, entries: map[hotkey.Action]hotkeyEntry{}, byID: map[uint32]hotkeyEntry{}}
}

func (table *hotkeyTable) nextID() uint32 {
	for {
		table.next++
		if table.next == 0 || table.next > table.maxID {
			table.next = 1
		}
		if _, used := table.byID[table.next]; !used {
			return table.next
		}
	}
}

func (table *hotkeyTable) Register(action hotkey.Action, key hotkey.Key) error {
	if old, ok := table.entries[action]; ok && old.key == key {
		return nil
	}
	id := table.nextID()
	registration, err := table.native.register(key, id)
	if err != nil {
		return err
	}
	if old, ok := table.entries[action]; ok {
		table.native.unregister(old.registration)
		delete(table.byID, old.id)
	}
	entry := hotkeyEntry{id: id, registration: registration, action: action, key: key}
	table.entries[action], table.byID[id] = entry, entry
	return nil
}

func (table *hotkeyTable) Unregister(action hotkey.Action) {
	if old, ok := table.entries[action]; ok {
		table.native.unregister(old.registration)
		delete(table.byID, old.id)
		delete(table.entries, action)
	}
}

// lookup maps a fired hot key ID to its action and key.
func (table *hotkeyTable) lookup(id uint32) (hotkey.Action, hotkey.Key, bool) {
	entry, ok := table.byID[id]
	return entry.action, entry.key, ok
}

// dispatchHotkey handles a fired hot key: it zooms, or, while rebinding,
// counts as the captured key (a bound key reaches its hot key before any
// capture UI sees it).
func dispatchHotkey(table *hotkeyTable, rebind *rebinder, core shellCore, id uint32) {
	action, key, ok := table.lookup(id)
	if !ok {
		return
	}
	if rebind.Active() {
		rebind.Captured(key, true, 0)
		return
	}
	core.Press(action)
}
