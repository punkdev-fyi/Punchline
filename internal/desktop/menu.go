package desktop

// Platform-neutral menu and tooltip model. Each platform renders these items
// natively; keeping the content here gives macOS and Windows the same menu.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/product"
)

// ItemKind is a menu item's type.
type ItemKind int

const (
	KindLabel ItemKind = iota
	KindCommand
	KindSeparator
	KindSubmenu
)

// CommandKind identifies what a menu item does.
type CommandKind int

const (
	CommandNone CommandKind = iota
	CommandToggleHotkeys
	CommandRebind
	CommandSelectCamera
	CommandToggleStartup
	CommandOpenFolder
	CommandOpenPermissions
	CommandQuit
)

// Command is the action attached to a menu item.
type Command struct {
	Kind   CommandKind
	Action hotkey.Action
	Camera camera.DeviceID
}

// Entry is one menu entry.
type Entry struct {
	Kind     ItemKind
	Text     string
	Checked  bool
	Disabled bool
	Command  Command
	Children []Entry
}

// StartupState describes start-at-login for the menu.
type StartupState struct {
	Enabled   bool
	Available bool
	Note      string // why it is unavailable, or refused
	// Refused is set when the user has turned it off in the system's own
	// settings, which the application cannot reverse.
	Refused bool
}

// String is the state in the words the install script prints.
func (state StartupState) String() string {
	switch {
	case state.Enabled:
		return "enabled"
	case state.Refused:
		return state.Note
	}
	return "disabled"
}

// PermissionState describes an OS permission the app needs (macOS Input
// Monitoring). Zero value means nothing to show.
type PermissionState struct {
	Missing bool
	Text    string
}

func separator() Entry { return Entry{Kind: KindSeparator} }

func label(text string) Entry { return Entry{Kind: KindLabel, Text: text, Disabled: true} }

// BuildMenu returns the tray / menu bar menu for a snapshot.
func BuildMenu(snapshot app.Snapshot, state StartupState, permission PermissionState, midiState MIDIState) []Entry {
	items := []Entry{label(product.DisplayName), label(CameraLine(snapshot))}
	if offered := midiLine(snapshot.Bindings, midiState); offered != "" {
		items = append(items, label(offered))
	}
	if permission.Missing {
		items = append(items, Entry{Kind: KindCommand, Text: permission.Text, Command: Command{Kind: CommandOpenPermissions}})
	}
	if snapshot.HotkeyProblem != "" {
		items = append(items, label("Hotkey problem: "+truncate(snapshot.HotkeyProblem, 70)))
	}
	if snapshot.SaveProblem != "" {
		items = append(items, label("Settings not saved: "+truncate(snapshot.SaveProblem, 66)))
	}
	if showChooser(snapshot) {
		var submenu []Entry
		for _, choice := range snapshot.Cameras {
			name := choice.Info.Name
			if !choice.Present {
				name += " (disconnected)"
			}
			submenu = append(submenu, Entry{
				Kind: KindCommand, Text: name, Checked: choice.Selected, Disabled: !choice.Present,
				Command: Command{Kind: CommandSelectCamera, Camera: choice.Info.ID},
			})
		}
		items = append(items, Entry{Kind: KindSubmenu, Text: "Select Camera", Children: submenu})
	}
	items = append(items, separator(),
		Entry{Kind: KindCommand, Text: "Hotkeys Enabled", Checked: snapshot.Enabled,
			Disabled: snapshot.Rebinding, Command: Command{Kind: CommandToggleHotkeys}})
	for _, offered := range actionEntries(snapshot) {
		action := offered.Action
		if snapshot.Rebinding && snapshot.RebindAction == action {
			items = append(items, label(fmt.Sprintf("%s: press a key now (Esc cancels)", action)))
			continue
		}
		items = append(items, Entry{
			Kind: KindCommand, Text: fmt.Sprintf("Rebind %s%s (%s)…", action, magnificationText(offered.Magnification), snapshot.Bindings.Get(action)),
			Disabled: snapshot.Rebinding, Command: Command{Kind: CommandRebind, Action: action},
		})
	}
	startText := "Start at Login"
	if state.Note != "" {
		startText += " (" + state.Note + ")"
	}
	items = append(items, separator(),
		Entry{Kind: KindCommand, Text: startText, Checked: state.Enabled, Disabled: !state.Available,
			Command: Command{Kind: CommandToggleStartup}},
		Entry{Kind: KindCommand, Text: "Open Settings Folder", Command: Command{Kind: CommandOpenFolder}},
		separator(),
		Entry{Kind: KindCommand, Text: "Quit", Command: Command{Kind: CommandQuit}},
	)
	return items
}

// actionEntries is the selected camera's actions; before the core reports
// any, Normal and Close-Up.
func actionEntries(snapshot app.Snapshot) []app.ActionEntry {
	if len(snapshot.Actions) > 0 {
		return snapshot.Actions
	}
	return []app.ActionEntry{{Action: hotkey.Normal}, {Action: hotkey.CloseUp}}
}

// magnificationText formats a magnification for the menu: " 2×", " 1.5×", or ""
// when unknown.
func magnificationText(magnification float64) string {
	if magnification <= 0 {
		return ""
	}
	return fmt.Sprintf(" %s×", strconv.FormatFloat(magnification, 'f', -1, 64))
}

func showChooser(snapshot app.Snapshot) bool {
	return len(snapshot.Cameras) > 1 || (len(snapshot.Cameras) == 1 && !snapshot.Cameras[0].Selected)
}

// CameraLine describes the camera status in one line.
func CameraLine(snapshot app.Snapshot) string {
	name := snapshot.Selected.Name
	switch snapshot.Status {
	case app.StatusConnected:
		return "Camera: " + name + " (connected)"
	case app.StatusConnecting:
		return "Camera: " + name + " (connecting…)"
	case app.StatusWaiting:
		return "Camera: " + name + " (disconnected)"
	case app.StatusError:
		if name == "" {
			return "Camera error: " + truncate(snapshot.Detail, 60)
		}
		return "Camera: " + name + " (error: " + truncate(snapshot.Detail, 50) + ")"
	case app.StatusNoCamera:
		if len(snapshot.Unsupported) > 0 {
			return "Camera: none supported (found " + truncate(strings.Join(snapshot.Unsupported, ", "), 60) + ")"
		}
		return "Camera: no supported camera connected"
	case app.StatusSelectCamera:
		return "Camera: choose one below"
	}
	return "Camera: searching…"
}

// windowsHoverLimit is the longest hover text Windows shows for a tray icon.
const windowsHoverLimit = 127

// Tooltip is the hover text within what Windows shows.
func Tooltip(snapshot app.Snapshot) string { return hoverText(snapshot, windowsHoverLimit) }

// hoverText summarises state for the icon's hover text, within limit characters
// when limit is above 0. Bindings that do not fit are left out as a whole, with a
// pointer to the menu, because a list cut short reads as a complete one.
func hoverText(snapshot app.Snapshot, limit int) string {
	bindings := "Hotkeys disabled"
	if snapshot.Enabled {
		var parts []string
		for _, entry := range actionEntries(snapshot) {
			name := map[hotkey.Action]string{hotkey.Normal: "normal", hotkey.Halfway: "halfway", hotkey.CloseUp: "close-up", hotkey.Tracking: "tracking", hotkey.Gestures: "gestures"}[entry.Action]
			parts = append(parts, fmt.Sprintf("%s %s", snapshot.Bindings.Get(entry.Action), name))
		}
		bindings = strings.Join(parts, " · ")
	}
	state := product.DisplayName + "\n" + strings.TrimPrefix(CameraLine(snapshot), "Camera: ") + "\n"
	if snapshot.HotkeyProblem != "" {
		state += "A hotkey could not be registered\n"
	}
	text := state + bindings
	if limit > 0 && len([]rune(text)) > limit {
		text = truncate(state+"Bindings: see the menu", limit)
	}
	return text
}

// Armed reports whether a press would zoom now (drives the icon style).
func Armed(snapshot app.Snapshot) bool {
	return snapshot.Enabled && snapshot.Status == app.StatusConnected && snapshot.HotkeyProblem == ""
}

func truncate(text string, limit int) string {
	characters := []rune(text)
	if len(characters) <= limit {
		return text
	}
	return string(characters[:limit-1]) + "…"
}
