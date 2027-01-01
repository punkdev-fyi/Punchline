//go:build darwin

package desktop

// macOS menu bar shell. The native half (shell_darwin.m) owns the Cocoa
// objects; this file holds the behaviour and mirrors shell_windows.go.
//
// Hotkeys use Carbon RegisterEventHotKey: no Input Monitoring or
// Accessibility permission is needed, the key is consumed (it does not also
// reach Teams), and a key another app holds exclusively is reported as
// unavailable. Rebinding captures the next key in a temporary panel (spec
// DCU-011 allows a temporary capture prompt), which also needs no
// permission. macOS has no key codes beyond F20, so F21-F24 cannot be bound.

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Carbon -framework IOKit -framework ServiceManagement
#include <stdlib.h>
#include "shell_darwin.h"
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/icon"
	"github.com/thescottbot/punchline/internal/midi"
	"github.com/thescottbot/punchline/internal/product"
	"github.com/thescottbot/punchline/internal/settings"
)

// Cocoa requires the main thread; main's goroutine starts on it.
func init() { runtime.LockOSThread() }

const (
	resultLinger         = 1500 * time.Millisecond
	deviceDebounce       = 700 * time.Millisecond
	iconPoints           = 18
	iconScale            = 2
	lockFileName         = product.ExeName + ".lock"
	osStatusHotKeyExists = -9878 // eventHotKeyExistsErr
)

// Shell is the macOS desktop integration.
type Shell struct {
	config     Config
	log        *log.Logger
	executable string
	lock       *os.File
	hotkeys    *hotkeyTable
	registrar  *macRegistrar
	rebind     *rebinder // set in RunUntilQuit
	core       *app.Core

	midi      *midi.Client
	midiState MIDIState // main thread

	commands []Command
	notice   string // shown in the menu until the next menu action

	usbGen int

	iconSet   bool
	lastStyle icon.Style
	lastTip   string

	timers       map[int]func()
	nextTimer    int
	shutdownDone bool
}

// shell is the single instance the native callbacks reach.
var shell *Shell

func lockPath(dir string) string { return filepath.Join(dir, lockFileName) }

// tryLock takes the single-instance lock and records this process's PID in
// it, or reports that another instance holds it.
func tryLock(dir string) (*os.File, bool, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, err
	}
	file, err := os.OpenFile(lockPath(dir), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if err == syscall.EWOULDBLOCK {
			return nil, true, nil
		}
		return nil, false, err
	}
	file.Truncate(0)
	file.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	return file, false, nil
}

// signalRunning sends signal to the instance holding the lock in dir.
// Signals rather than distributed notifications: they need no window
// server session and work from any shell or launchd.
func signalRunning(dir string, signal syscall.Signal) bool {
	content, err := os.ReadFile(lockPath(dir))
	if err != nil {
		return false
	}
	processID, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil || processID <= 0 || processID == os.Getpid() {
		return false
	}
	return syscall.Kill(processID, signal) == nil
}

// New claims the single-instance lock and sets up the menu bar item. A
// second launch opens the running instance's menu and returns
// ErrAlreadyRunning.
func New(config Config) (*Shell, error) {
	config.defaults()
	file, held, err := tryLock(config.SettingsDir)
	if err != nil {
		return nil, fmt.Errorf("single-instance lock: %w", err)
	}
	if held {
		signalRunning(config.SettingsDir, syscall.SIGUSR1) // opens its menu
		return nil, ErrAlreadyRunning
	}
	running := &Shell{config: config, log: config.Logger, lock: file, timers: map[int]func(){}}
	if executable, err := os.Executable(); err == nil {
		running.executable = executable
	}
	running.hotkeys = newHotkeyTable(carbonHotkeys{}, 1<<31)
	running.registrar = &macRegistrar{shell: running}
	shell = running
	C.pl_app_init()
	return running, nil
}

// Registrar returns the OS hotkey registrar for the core.
func (shell *Shell) Registrar() app.Registrar { return shell.registrar }

// Changed may be called from any goroutine when core state changes.
func (shell *Shell) Changed() {
	shell.onMain(func() {
		if shell.core != nil {
			shell.core.SyncHotkeys() // e.g. the selected camera gained or lost a halfway level
		}
		shell.updateIcon()
	}, false)
}

// RunUntilQuit shows the menu bar item, starts the core and runs the Cocoa event loop
// until Quit.
func (shell *Shell) RunUntilQuit(core *app.Core, notices []string) error {
	shell.core = core
	shell.rebind = &rebinder{core: core, prompts: panelUI{shell}, log: shell.log}
	shell.updateIcon()
	C.pl_watch_usb()
	if err := core.Start(); err != nil {
		shell.log.Printf("notice: hotkey problem: %v", err) // the menu shows it too
	}
	shell.startMIDI()
	if len(notices) > 0 {
		shell.setNotice("Settings: " + strings.Join(notices, "; "))
	}
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGUSR1)
	go func() {
		for received := range signals {
			if received == syscall.SIGUSR1 {
				shell.onMain(func() { C.pl_open_menu() }, false)
				continue
			}
			shell.log.Printf("signal %v", received)
			shell.onMain(shell.quit, false)
			return
		}
	}()
	shell.log.Printf("running; exe %s", shell.executable)
	C.pl_app_run()
	signal.Stop(signals)
	shell.shutdown()
	shell.release()
	return nil
}

// loginItemRefused asks macOS about a launch agent. It needs no permission.
func loginItemRefused(launchAgent string) bool {
	path := C.CString(launchAgent)
	defer C.free(unsafe.Pointer(path))
	return C.pl_login_item_refused(path) != 0
}

// RequestQuit asks a running instance to quit. It reports whether one was
// running.
func RequestQuit() bool {
	dir, err := settings.Dir()
	if err != nil {
		return false
	}
	file, held, err := tryLock(dir)
	if err != nil {
		return false
	}
	if !held {
		file.Close()
		return false
	}
	return signalRunning(dir, syscall.SIGTERM)
}

func (shell *Shell) quit() {
	shell.log.Printf("quit requested")
	shell.shutdown()
	C.pl_app_stop()
}

func (shell *Shell) shutdown() {
	if shell.shutdownDone {
		return
	}
	shell.shutdownDone = true
	shell.stopCapture()
	if shell.midi != nil {
		shell.midi.Close()
		shell.midi = nil
	}
	if shell.core != nil {
		shell.core.Shutdown()
	}
}

func (shell *Shell) release() {
	if shell.lock != nil {
		shell.lock.Close()
		shell.lock = nil
	}
}

// main-thread plumbing

func (shell *Shell) onMain(action func(), wait bool) {
	callback := cgo.NewHandle(action)
	nativeWait := C.int(0)
	if wait {
		nativeWait = 1
	}
	C.pl_dispatch_main(C.uintptr_t(callback), nativeWait)
}

// after runs action on the main thread after delay. Call on the main thread.
func (shell *Shell) after(delay time.Duration, action func()) {
	shell.nextTimer++
	shell.timers[shell.nextTimer] = action
	C.pl_after(C.double(delay.Seconds()), C.int(shell.nextTimer))
}

// guard logs a panic from a native callback instead of crashing the app.
func guard(where string) {
	if failure := recover(); failure != nil && shell != nil {
		shell.log.Printf("panic in %s: %v\n%s", where, failure, debug.Stack())
	}
}

//export goMainCall
func goMainCall(handleValue C.uintptr_t) {
	defer guard("main-thread call")
	callback := cgo.Handle(handleValue)
	action := callback.Value().(func())
	callback.Delete()
	action()
}

//export goTimer
func goTimer(token C.int) {
	defer guard("timer")
	if shell == nil {
		return
	}
	action, ok := shell.timers[int(token)]
	delete(shell.timers, int(token))
	if ok {
		action()
	}
}

//export goTerminate
func goTerminate() {
	defer guard("terminate")
	if shell != nil {
		shell.log.Printf("session ending")
		shell.shutdown()
	}
}

//export goUSBChanged
func goUSBChanged() {
	defer guard("usb change")
	running := shell
	if running == nil || running.core == nil {
		return
	}
	running.usbGen++
	generation := running.usbGen
	running.after(deviceDebounce, func() {
		if generation == running.usbGen && running.core != nil {
			running.core.TriggerRescan()
		}
	})
}

// menu bar item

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

func (shell *Shell) updateIcon() {
	snapshot := shell.snapshot()
	style, hover := styleFor(snapshot), hoverText(snapshot, 0) // macOS has no limit
	if shell.iconSet && style == shell.lastStyle && hover == shell.lastTip {
		return
	}
	side := iconPoints * iconScale
	pixels := toRGBAPremultiplied(icon.Render(side, style))
	nativeText := C.CString(hover)
	defer C.free(unsafe.Pointer(nativeText))
	C.pl_set_icon(unsafe.Pointer(&pixels[0]), C.int(side), C.double(iconPoints), nativeText)
	shell.iconSet, shell.lastStyle, shell.lastTip = true, style, hover
}

// toRGBAPremultiplied converts icon.Render's straight-alpha BGRA to the
// premultiplied RGBA an NSBitmapImageRep expects by default.
func toRGBAPremultiplied(source []byte) []byte {
	pixels := make([]byte, len(source))
	for i := 0; i+3 < len(source); i += 4 {
		alpha := uint32(source[i+3])
		pixels[i+0] = byte(uint32(source[i+2]) * alpha / 255)
		pixels[i+1] = byte(uint32(source[i+1]) * alpha / 255)
		pixels[i+2] = byte(uint32(source[i+0]) * alpha / 255)
		pixels[i+3] = byte(alpha)
	}
	return pixels
}

func (shell *Shell) setNotice(text string) {
	shell.notice = text
	shell.log.Printf("notice: %s", text)
}

//export goBuildMenu
func goBuildMenu(menu unsafe.Pointer) {
	defer guard("menu")
	running := shell
	if running == nil || running.core == nil {
		return
	}
	items := BuildMenu(running.core.Snapshot(), startupState(running.executable), PermissionState{}, running.midiState)
	if running.notice != "" && len(items) >= 2 {
		items = append(items[:2], append([]Entry{label(truncate(running.notice, 90))}, items[2:]...)...)
	}
	running.commands = running.commands[:0]
	running.addItems(menu, items)
}

func (shell *Shell) addItems(menu unsafe.Pointer, items []Entry) {
	nativeBool := func(value bool) C.int {
		if value {
			return 1
		}
		return 0
	}
	for _, entry := range items {
		tag := 0
		if entry.Kind == KindCommand {
			shell.commands = append(shell.commands, entry.Command)
			tag = len(shell.commands)
		}
		text := C.CString(entry.Text)
		submenu := C.pl_menu_add(menu, C.int(entry.Kind), text, nativeBool(entry.Checked), nativeBool(entry.Disabled), C.int(tag))
		C.free(unsafe.Pointer(text))
		if entry.Kind == KindSubmenu && submenu != nil {
			shell.addItems(submenu, entry.Children)
		}
	}
}

//export goMenuAction
func goMenuAction(tag C.int) {
	defer guard("menu action")
	running := shell
	if running == nil || running.core == nil || int(tag) < 1 || int(tag) > len(running.commands) {
		return
	}
	running.notice = ""
	running.perform(running.commands[tag-1])
}

func (shell *Shell) perform(command Command) {
	switch command.Kind {
	case CommandToggleHotkeys:
		if err := shell.core.SetEnabled(!shell.core.Snapshot().Enabled); err != nil {
			shell.setNotice("Hotkey problem: " + err.Error())
		}
	case CommandRebind:
		shell.rebind.Start(command.Action)
	case CommandSelectCamera:
		shell.core.SelectCamera(command.Camera)
	case CommandToggleStartup:
		state, err := toggleStartup(shell.executable)
		if err != nil {
			shell.setNotice("Start at Login: could not change: " + err.Error())
			break
		}
		shell.log.Printf("start at login: %v (%s)", state, shell.executable)
		if state.Refused {
			shell.setNotice("Turn Punchline on under Login Items to start at login")
			C.pl_open_login_items()
		}
	case CommandOpenFolder:
		nativePath := C.CString(shell.config.SettingsDir)
		C.pl_open_path(nativePath)
		C.free(unsafe.Pointer(nativePath))
	case CommandQuit:
		shell.quit()
		return
	}
	shell.updateIcon()
}

// rebind capture
//
// The shared rebinder (rebind.go) runs the flow; the native half is a
// temporary panel that becomes key and swallows the next key down.

type panelUI struct{ shell *Shell }

func (prompts panelUI) Prompt(title, text string) error {
	nativeTitle, nativeText := C.CString(title), C.CString(text)
	C.pl_capture_show(nativeTitle, nativeText)
	C.free(unsafe.Pointer(nativeTitle))
	C.free(unsafe.Pointer(nativeText))
	return nil
}

// Result shows the outcome in the panel, then closes it unless another
// rebind has started meanwhile.
func (prompts panelUI) Result(title, text string, warn bool) {
	nativeText := C.CString(text)
	C.pl_capture_text(nativeText)
	C.free(unsafe.Pointer(nativeText))
	generation := prompts.shell.rebind.generation
	prompts.shell.after(resultLinger, func() {
		if !prompts.shell.rebind.Active() && prompts.shell.rebind.generation == generation {
			C.pl_capture_close()
		}
	})
	prompts.shell.updateIcon()
}

func (prompts panelUI) After(delay time.Duration, action func()) { prompts.shell.after(delay, action) }

//export goCaptureKey
func goCaptureKey(code C.ushort) {
	defer guard("capture")
	running := shell
	if running == nil || running.rebind == nil {
		return
	}
	captured := uint16(code)
	if captured == kvkEscape {
		running.rebind.Captured(hotkey.Cancel, true, uint32(captured))
		return
	}
	key, ok := keyByCode[captured]
	running.rebind.Captured(key, ok, uint32(captured))
}

//export goCaptureCancel
func goCaptureCancel() {
	defer guard("capture cancel")
	if running := shell; running != nil && running.rebind != nil && running.rebind.Abort("panel closed or lost focus") {
		C.pl_capture_close()
	}
}

func (shell *Shell) stopCapture() {
	if shell.rebind != nil {
		shell.rebind.Abort("shutdown")
	}
	C.pl_capture_close()
}

// hotkeys

// carbonHotkeys registers Carbon hot keys (main thread only).
type carbonHotkeys struct{}

func (carbonHotkeys) register(key hotkey.Key, id uint32) (any, error) {
	code, ok := codeByKey[key]
	if !ok {
		return nil, fmt.Errorf("%s is not available on macOS: %w", key, hotkey.ErrUnsupportedKey)
	}
	var reference unsafe.Pointer
	switch status := C.pl_hotkey_register(C.int(code), C.uint32_t(id), &reference); {
	case status == osStatusHotKeyExists:
		return nil, fmt.Errorf("%s is held by another application: %w", key, hotkey.ErrUnavailable)
	case status != 0:
		return nil, fmt.Errorf("%s: RegisterEventHotKey failed (OSStatus %d): %w", key, int(status), hotkey.ErrUnavailable)
	}
	return reference, nil
}

func (carbonHotkeys) unregister(registration any) {
	if reference, ok := registration.(unsafe.Pointer); ok {
		C.pl_hotkey_unregister(reference)
	}
}

// macRegistrar is the core's Registrar: the shared table, always on the main
// thread.
type macRegistrar struct{ shell *Shell }

func (registrar *macRegistrar) Register(action hotkey.Action, key hotkey.Key) error {
	var err error
	registrar.shell.onMain(func() { err = registrar.shell.hotkeys.Register(action, key) }, true)
	return err
}

func (registrar *macRegistrar) Unregister(action hotkey.Action) {
	registrar.shell.onMain(func() { registrar.shell.hotkeys.Unregister(action) }, true)
}

//export goHotkey
func goHotkey(id C.uint32_t) {
	defer guard("hotkey")
	if running := shell; running != nil && running.core != nil && running.rebind != nil {
		dispatchHotkey(running.hotkeys, running.rebind, running.core, uint32(id))
	}
}

// ReportStartFailure shows a system alert saying why the application could not
// start, and returns when it is dismissed.
func ReportStartFailure(failure error) {
	title, text := startFailureText(failure)
	alertTitle, alertText := C.CString(title), C.CString(text)
	defer C.free(unsafe.Pointer(alertTitle))
	defer C.free(unsafe.Pointer(alertText))
	C.pl_alert(alertTitle, alertText)
}

// MIDI

// startMIDI listens to every MIDI input (CoreMIDI is multi-client, so RØDE
// Central or a DAW keeps working). Opened on the main thread so source
// changes arrive on its run loop. A failure is shown in the menu; keys keep
// working.
func (shell *Shell) startMIDI() {
	shell.midiState.Supported = true
	router := midiRouter{
		core:   shell.core,
		onUI:   func(action func()) { shell.onMain(action, false) },
		rebind: func(key hotkey.Key) { shell.rebind.Captured(key, true, 0) },
	}
	client, err := midi.Open(router.Event, func(sources []midi.Source) {
		shell.onMain(func() { shell.setMIDISources(sources) }, false)
	})
	if err != nil {
		shell.midiState.Fault = err.Error()
		shell.log.Printf("MIDI: %v", err)
		return
	}
	shell.midi = client
	shell.rebind.midi = true
	shell.setMIDISources(client.Sources())
}

func (shell *Shell) setMIDISources(sources []midi.Source) {
	names := midiInputNames(sources)
	shell.midiState.Sources = names
	shell.log.Printf("MIDI inputs: %v", names)
}
