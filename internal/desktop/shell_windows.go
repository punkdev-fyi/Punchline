//go:build windows

package desktop

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/icon"
	"github.com/thescottbot/punchline/internal/product"
)

// The Win32 message loop and every window, hotkey and hook call must stay on
// the thread that created the window: the main thread.
func init() { runtime.LockOSThread() }

const (
	className      = "Punchline.TrayWindow"
	mutexName      = `Local\Punchline.SingleInstance`
	trayID         = 1
	timerDevice    = 1
	timerUnhook    = 3
	timerDynamic   = 100 // first ID for timers from After
	deviceDebounce = 700 * time.Millisecond
)

// Shell is the Windows desktop integration: a hidden window owning the tray
// icon, hotkeys and the temporary key-capture hook.
type Shell struct {
	config          Config
	log             *log.Logger
	executable      string
	programInstance windows.Handle
	window          windows.HWND
	mutex           windows.Handle
	hotkeys         *hotkeyTable
	rebind          *rebinder // set in RunUntilQuit
	core            *app.Core
	taskbar         uint32

	icons    map[icon.Style]windows.Handle
	iconSize int
	trayUp   bool
	lastTip  string
	notices  noticeHolder
	lastIcon icon.Style

	wndProc  uintptr
	hookProc uintptr
	hook     uintptr // installed while capturing, and until the captured key's key-up
	capture  struct {
		pressed   uint32 // the captured key, whose key-up is swallowed too
		finishing bool   // key captured; waiting for its key-up to unhook
	}
	timers       map[uintptr]func()
	nextTimer    uintptr
	shutdownDone bool
}

// New claims the single-instance lock and creates the hidden window.
func New(config Config) (*Shell, error) {
	config.defaults()
	running := &Shell{config: config, log: config.Logger, icons: map[icon.Style]windows.Handle{}, timers: map[uintptr]func(){}}

	mutex, err := windows.CreateMutex(nil, false, utf16Pointer(mutexName))
	if err == windows.ERROR_ALREADY_EXISTS {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		if window := findWindow(); window != 0 {
			postMessage(window, wmAlreadyRunning, 0, 0)
		}
		return nil, ErrAlreadyRunning
	}
	if err != nil {
		return nil, fmt.Errorf("single-instance lock: %w", err)
	}
	running.mutex = mutex

	procSetProcessDpiAwarenessCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	if executable, err := os.Executable(); err == nil {
		running.executable = executable
	}
	handleValue, _, _ := procGetModuleHandleW.Call(0)
	running.programInstance = windows.Handle(handleValue)
	running.wndProc = windows.NewCallback(running.windowProc)
	running.hookProc = windows.NewCallback(running.keyboardProc)
	result, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Pointer("TaskbarCreated"))))
	running.taskbar = uint32(result)

	class := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:   running.wndProc,
		Instance:  running.programInstance,
		ClassName: utf16Pointer(className),
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		running.release()
		return nil, fmt.Errorf("RegisterClassEx: %w", err)
	}
	// A hidden top-level (not message-only) window, so it receives the
	// TaskbarCreated and WM_DEVICECHANGE broadcasts. It is never shown.
	created, _, err := procCreateWindowExW.Call(wsExToolWindow,
		uintptr(unsafe.Pointer(utf16Pointer(className))), uintptr(unsafe.Pointer(utf16Pointer(product.DisplayName))),
		wsPopup, 0, 0, 0, 0, 0, 0, uintptr(running.programInstance), 0)
	if created == 0 {
		running.release()
		return nil, fmt.Errorf("CreateWindowEx: %w", err)
	}
	running.window = windows.HWND(created)
	running.hotkeys = newHotkeyTable(winHotkeys{window: running.window}, 0xBFFF) // RegisterHotKey's application ID range
	return running, nil
}

// Registrar returns the OS hotkey registrar for the core.
func (shell *Shell) Registrar() app.Registrar { return shell.hotkeys }

// Changed may be called from any goroutine when core state changes.
func (shell *Shell) Changed() {
	if shell.window != 0 {
		postMessage(shell.window, wmStateChanged, 0, 0)
	}
}

// RunUntilQuit shows the tray icon, starts the core and runs the message loop until
// Quit. notices are shown once as a notification (e.g. settings problems).
func (shell *Shell) RunUntilQuit(core *app.Core, notices []string) error {
	shell.core = core
	shell.rebind = &rebinder{core: core, prompts: hookUI{shell}, log: shell.log}
	shell.addTray()
	if title, text := startupNotice(core.Start(), notices); title != "" {
		shell.notify(title, text, true)
	}
	shell.log.Printf("running; exe %s", shell.executable)
	var message windowMessage
	for {
		result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
	}
	shell.shutdown()
	shell.release()
	return nil
}

// messageBoxError is MB_ICONERROR with an OK button.
const messageBoxError = 0x10

// ReportStartFailure shows a system alert saying why the application could not
// start, and returns when it is dismissed.
func ReportStartFailure(failure error) {
	title, text := startFailureText(failure)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(utf16Pointer(text))), uintptr(unsafe.Pointer(utf16Pointer(title))), messageBoxError)
}

// RequestQuit asks a running instance to quit. It reports whether one was
// found.
func RequestQuit() bool {
	window := findWindow()
	if window != 0 {
		postMessage(window, wmClose, 0, 0)
	}
	return window != 0
}

func findWindow() windows.HWND {
	handleValue, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Pointer(className))), 0)
	return windows.HWND(handleValue)
}

func (shell *Shell) shutdown() {
	if shell.shutdownDone {
		return
	}
	shell.shutdownDone = true
	shell.stopCapture()
	if shell.core != nil {
		shell.core.Shutdown()
	}
	shell.removeTray()
}

func (shell *Shell) release() {
	for style, iconHandle := range shell.icons {
		procDestroyIcon.Call(uintptr(iconHandle))
		delete(shell.icons, style)
	}
	if shell.mutex != 0 {
		windows.CloseHandle(shell.mutex)
		shell.mutex = 0
	}
}

func (running *Shell) windowProc(window, message, wordParameter, longParameter uintptr) (answer uintptr) {
	defer func() {
		if failure := recover(); failure != nil {
			running.log.Printf("panic in window procedure: %v\n%s", failure, debug.Stack())
			answer = 0
		}
	}()
	switch uint32(message) {
	case wmHotkey:
		if running.core != nil && running.rebind != nil {
			dispatchHotkey(running.hotkeys, running.rebind, running.core, uint32(wordParameter))
		}
		return 0
	case wmTrayCallback:
		switch loword(longParameter) {
		case wmContextMenu, ninSelect, ninKeySelect:
			running.showMenu(int32(int16(loword(wordParameter))), int32(int16(hiword(wordParameter))))
		}
		return 0
	case wmStateChanged:
		if running.core != nil {
			running.core.SyncHotkeys() // e.g. the selected camera gained or lost a halfway level
		}
		running.updateTray()
		return 0
	case wmCaptured:
		running.onCaptured(uint32(wordParameter))
		return 0
	case wmCaptureKeyUp:
		if running.capture.finishing {
			running.stopHook()
		}
		return 0
	case wmTimer:
		procKillTimer.Call(window, wordParameter)
		switch wordParameter {
		case timerDevice:
			if running.core != nil {
				running.core.TriggerRescan()
			}
		case timerUnhook:
			running.stopHook()
		default:
			if action, ok := running.timers[wordParameter]; ok {
				delete(running.timers, wordParameter)
				action()
			}
		}
		return 0
	case wmDeviceChange:
		switch wordParameter {
		case dbtDevNodesChanged, dbtDeviceArrival, dbtDeviceRemoveComplete:
			procSetTimer.Call(window, timerDevice, uintptr(deviceDebounce/time.Millisecond), 0)
		}
		return 1
	case wmAlreadyRunning:
		running.notify(product.DisplayName, "Already running. Use the tray icon to change settings.", false)
		return 0
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		if wordParameter != 0 {
			running.log.Printf("session ending")
			running.shutdown()
		}
		return 0
	case wmClose:
		running.log.Printf("quit requested")
		running.shutdown()
		procDestroyWindow.Call(window)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	if running.taskbar != 0 && uint32(message) == running.taskbar {
		running.log.Printf("taskbar restarted; restoring tray icon")
		running.trayUp = false
		running.addTray()
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(window, message, wordParameter, longParameter)
	return result
}

// tray

func (shell *Shell) iconFor(style icon.Style) windows.Handle {
	if iconHandle, ok := shell.icons[style]; ok {
		return iconHandle
	}
	if shell.iconSize == 0 {
		size, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
		shell.iconSize = int(size)
		if shell.iconSize < 16 {
			shell.iconSize = 16
		}
	}
	iconHandle, err := createIcon(shell.iconSize, icon.Render(shell.iconSize, style))
	if err != nil {
		shell.log.Printf("creating icon: %v", err)
	}
	shell.icons[style] = iconHandle
	return iconHandle
}

func (shell *Shell) trayIconData() notifyIconData {
	return notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), Window: shell.window, ID: trayID}
}

func (shell *Shell) addTray() {
	snapshot := shell.snapshot()
	style := styleFor(snapshot)
	iconData := shell.trayIconData()
	iconData.Flags = nifMessage | nifIcon | nifTip | nifShowTip
	iconData.CallbackMessage = wmTrayCallback
	iconData.Icon = shell.iconFor(style)
	hover := Tooltip(snapshot)
	copyUTF16(iconData.HoverText[:], hover)
	if result, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&iconData))); result == 0 {
		// Explorer may not be ready yet at login; TaskbarCreated will retry.
		shell.log.Printf("tray icon not added yet; waiting for the taskbar")
		return
	}
	iconData.Version = notifyIconV4
	procShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&iconData)))
	shell.trayUp, shell.lastTip, shell.lastIcon = true, hover, style
	if waiting, held := shell.notices.release(); held {
		shell.notify(waiting.title, waiting.text, waiting.warning)
	}
}

func (shell *Shell) updateTray() {
	if !shell.trayUp {
		return
	}
	snapshot := shell.snapshot()
	style, hover := styleFor(snapshot), Tooltip(snapshot)
	if style == shell.lastIcon && hover == shell.lastTip {
		return
	}
	iconData := shell.trayIconData()
	iconData.Flags = nifIcon | nifTip | nifShowTip
	iconData.Icon = shell.iconFor(style)
	copyUTF16(iconData.HoverText[:], hover)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&iconData)))
	shell.lastTip, shell.lastIcon = hover, style
}

func (shell *Shell) removeTray() {
	if !shell.trayUp {
		return
	}
	iconData := shell.trayIconData()
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&iconData)))
	shell.trayUp = false
}

// notify shows a silent tray notification. Used for results of actions the
// user just took and for problems that need attention.
func (shell *Shell) notify(title, text string, warn bool) {
	shell.log.Printf("notice: %s: %s", title, text)
	if !shell.notices.showNow(notice{title: title, text: text, warning: warn}, shell.trayUp) {
		return
	}
	iconData := shell.trayIconData()
	iconData.Flags = nifInfo
	iconData.InfoFlags = niifInfo | niifNoSound
	if warn {
		iconData.InfoFlags = niifWarning | niifNoSound
	}
	copyUTF16(iconData.InfoTitle[:], title)
	copyUTF16(iconData.Info[:], text)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&iconData)))
}

func (shell *Shell) snapshot() app.Snapshot {
	if shell.core == nil {
		return app.Snapshot{Bindings: hotkey.DefaultBindings()}
	}
	return shell.core.Snapshot()
}

func styleFor(snapshot app.Snapshot) icon.Style {
	if Armed(snapshot) {
		return icon.Active
	}
	return icon.Inactive
}

// menu

func (shell *Shell) showMenu(left, top int32) {
	if shell.core == nil {
		return
	}
	items := BuildMenu(shell.core.Snapshot(), startupState(shell.executable), PermissionState{}, MIDIState{}) // MIDI: planned (winmm)
	var commands []Command
	nativeMenu := buildNativeMenu(items, &commands)
	defer procDestroyMenu.Call(nativeMenu)
	if left == 0 && top == 0 {
		var pointer point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pointer)))
		left, top = pointer.Horizontal, pointer.Vertical
	}
	procSetForegroundWindow.Call(uintptr(shell.window))
	id, _, _ := procTrackPopupMenu.Call(nativeMenu, tpmReturnCmd|tpmNoNotify|tpmRightButton,
		uintptr(left), uintptr(top), 0, uintptr(shell.window), 0)
	postMessage(shell.window, wmNull, 0, 0)
	if id == 0 || int(id) > len(commands) {
		return
	}
	shell.perform(commands[id-1])
}

func buildNativeMenu(items []Entry, commands *[]Command) uintptr {
	nativeMenu, _, _ := procCreatePopupMenu.Call()
	for _, entry := range items {
		text := strings.ReplaceAll(entry.Text, "&", "&&")
		flags := uintptr(mfString)
		if entry.Disabled {
			flags |= mfGrayed
		}
		if entry.Checked {
			flags |= mfChecked
		}
		switch entry.Kind {
		case KindSeparator:
			procAppendMenuW.Call(nativeMenu, mfSeparator, 0, 0)
		case KindSubmenu:
			submenu := buildNativeMenu(entry.Children, commands)
			procAppendMenuW.Call(nativeMenu, flags|mfPopup, submenu, uintptr(unsafe.Pointer(utf16Pointer(text))))
		case KindLabel:
			procAppendMenuW.Call(nativeMenu, flags|mfGrayed, 0, uintptr(unsafe.Pointer(utf16Pointer(text))))
		default:
			*commands = append(*commands, entry.Command)
			procAppendMenuW.Call(nativeMenu, flags, uintptr(len(*commands)), uintptr(unsafe.Pointer(utf16Pointer(text))))
		}
	}
	return nativeMenu
}

func (shell *Shell) perform(command Command) {
	switch command.Kind {
	case CommandToggleHotkeys:
		on := !shell.core.Snapshot().Enabled
		if err := shell.core.SetEnabled(on); err != nil {
			shell.notify("Hotkey problem", err.Error(), true)
		}
	case CommandRebind:
		shell.rebind.Start(command.Action)
	case CommandSelectCamera:
		shell.core.SelectCamera(command.Camera)
	case CommandToggleStartup:
		on := !startupState(shell.executable).Enabled
		if err := setStartup(shell.executable, on); err != nil {
			shell.notify("Start at Login", "Could not change: "+err.Error(), true)
		} else {
			shell.log.Printf("start at login = %v (%s)", on, shell.executable)
		}
	case CommandOpenFolder:
		windows.ShellExecute(windows.Handle(shell.window), utf16Pointer("open"), utf16Pointer(shell.config.SettingsDir), nil, nil, windows.SW_SHOWNORMAL)
	case CommandQuit:
		postMessage(shell.window, wmClose, 0, 0)
	}
	shell.updateTray()
}

// rebind capture
//
// The shared rebinder (rebind.go) runs the flow. The native half is a
// temporary low-level keyboard hook that captures the next key system-wide,
// so no window is needed, and swallows it (down and up) so it does not reach
// the focused application. The hook exists only while capturing.

type hookUI struct{ shell *Shell }

func (prompts hookUI) Prompt(title, text string) error {
	shell := prompts.shell
	shell.stopHook()
	handleValue, _, err := procSetWindowsHookExW.Call(whKeyboardLL, shell.hookProc, uintptr(shell.programInstance), 0)
	if handleValue == 0 {
		return err
	}
	shell.hook = handleValue
	shell.capture.pressed, shell.capture.finishing = 0, false
	shell.notify(title, text, false)
	return nil
}

// Result reports the outcome. The hook stays until the captured key's
// key-up so that is swallowed too; with no key captured it goes now.
func (prompts hookUI) Result(title, text string, warn bool) {
	shell := prompts.shell
	shell.notify(title, text, warn)
	if shell.capture.pressed == 0 {
		shell.stopHook()
	} else {
		shell.capture.finishing = true
	}
	shell.updateTray()
}

func (prompts hookUI) After(delay time.Duration, action func()) {
	shell := prompts.shell
	if shell.nextTimer < timerDynamic {
		shell.nextTimer = timerDynamic
	}
	shell.nextTimer++
	shell.timers[shell.nextTimer] = action
	procSetTimer.Call(uintptr(shell.window), shell.nextTimer, uintptr(delay/time.Millisecond), 0)
}

func (running *Shell) keyboardProc(code, wordParameter, longParameter uintptr) uintptr {
	if int32(code) == hcAction && running.hook != 0 {
		pressed := hookStruct(longParameter)
		virtualKey := pressed.VkCode
		switch uint32(wordParameter) {
		case wmKeyDown, wmSysKeyDown:
			if !running.capture.finishing && !isModifierKey(virtualKey) {
				if running.capture.pressed == 0 {
					running.capture.pressed = virtualKey
					postMessage(running.window, wmCaptured, uintptr(virtualKey), 0)
				}
				return 1
			}
		case wmKeyUp, wmSysKeyUp:
			if virtualKey == running.capture.pressed && virtualKey != 0 {
				postMessage(running.window, wmCaptureKeyUp, uintptr(virtualKey), 0)
				return 1
			}
		}
	}
	result, _, _ := procCallNextHookEx.Call(0, code, wordParameter, longParameter)
	return result
}

func (shell *Shell) onCaptured(virtualKey uint32) {
	if shell.rebind == nil || !shell.rebind.Active() {
		return
	}
	// Safety net: release the hook even if the key-up never arrives.
	procSetTimer.Call(uintptr(shell.window), timerUnhook, 3000, 0)
	if virtualKey == vkEscape {
		shell.rebind.Captured(hotkey.Cancel, true, virtualKey)
		return
	}
	key, ok := keyByVirtualKey[virtualKey]
	shell.rebind.Captured(key, ok, virtualKey)
}

// stopCapture abandons any rebind (shutdown) and removes the hook.
func (shell *Shell) stopCapture() {
	if shell.rebind != nil {
		shell.rebind.Abort("shutdown")
	}
	shell.stopHook()
}

func (shell *Shell) stopHook() {
	if shell.hook != 0 {
		procUnhookWindowsHookEx.Call(shell.hook)
		shell.hook = 0
	}
	procKillTimer.Call(uintptr(shell.window), timerUnhook)
	shell.capture.finishing, shell.capture.pressed = false, 0
	shell.updateTray()
}
