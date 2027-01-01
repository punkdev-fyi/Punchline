package desktop

import (
	"errors"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/mock"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/settings"
)

// fakes

type uiEvent struct {
	kind, title, text string
	warn              bool
}

type fakeUI struct {
	events    []uiEvent
	timers    []func()
	promptErr error
}

func (prompts *fakeUI) Prompt(title, text string) error {
	prompts.events = append(prompts.events, uiEvent{kind: "prompt", title: title, text: text})
	return prompts.promptErr
}

func (prompts *fakeUI) Result(title, text string, warn bool) {
	prompts.events = append(prompts.events, uiEvent{kind: "result", title: title, text: text, warn: warn})
}

func (prompts *fakeUI) After(delay time.Duration, action func()) {
	if delay != captureTimeout {
		panic("unexpected timer")
	}
	prompts.timers = append(prompts.timers, action)
}

func (prompts *fakeUI) last() uiEvent { return prompts.events[len(prompts.events)-1] }

// fakeNative records native hot key calls in order.
type fakeNative struct {
	calls []string
	taken map[hotkey.Key]bool
	live  map[uint32]hotkey.Key
}

func newFakeNative() *fakeNative {
	return &fakeNative{taken: map[hotkey.Key]bool{}, live: map[uint32]hotkey.Key{}}
}

func (native *fakeNative) register(key hotkey.Key, id uint32) (any, error) {
	native.calls = append(native.calls, "reg "+string(key))
	if native.taken[key] {
		return nil, hotkey.ErrUnavailable
	}
	for _, held := range native.live {
		if held == key {
			return nil, hotkey.ErrUnavailable // the OS refuses a second registration
		}
	}
	native.live[id] = key
	return id, nil
}

func (native *fakeNative) unregister(registration any) {
	id := registration.(uint32)
	native.calls = append(native.calls, "unreg "+string(native.live[id]))
	delete(native.live, id)
}

type storeFunc func(settings.Settings) error

func (save storeFunc) Save(loaded settings.Settings) error { return save(loaded) }

// rig wires a real core, the shared table as its registrar, and the rebinder.
type shellRig struct {
	t       *testing.T
	core    *app.Core
	camera  *mock.Adapter
	native  *fakeNative
	table   *hotkeyTable
	prompts *fakeUI
	rebind  *rebinder
	saved   []settings.Settings

	saveFailure error
}

func newShellRig(t *testing.T) *shellRig {
	bench := &shellRig{t: t, camera: mock.New("mock"), native: newFakeNative(), prompts: &fakeUI{}}
	bench.table = newHotkeyTable(bench.native, 1000)
	bench.core = app.New(app.Options{
		Adapters:  []camera.Adapter{bench.camera},
		Registrar: bench.table,
		Store: storeFunc(func(loaded settings.Settings) error {
			bench.saved = append(bench.saved, loaded.Clone())
			return bench.saveFailure
		}),
		Settings: settings.Defaults(),
	})
	t.Cleanup(bench.core.Shutdown)
	bench.rebind = &rebinder{core: bench.core, prompts: bench.prompts, log: log.New(io.Discard, "", 0)}
	if err := bench.core.Start(); err != nil {
		t.Fatal(err)
	}
	return bench
}

func (bench *shellRig) binding(action hotkey.Action) hotkey.Key {
	return bench.core.Snapshot().Bindings.Get(action)
}

// rebinder

func TestRebindSuccessRegistersThenPersists(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.CloseUp)
	if !bench.rebind.Active() || !bench.core.Snapshot().Rebinding {
		t.Fatal("not rebinding")
	}
	if event := bench.prompts.last(); event.kind != "prompt" || event.title != "Rebind Close-Up" || !strings.Contains(event.text, "currently F14") {
		t.Fatalf("%+v", event)
	}
	bench.rebind.Captured("F18", true, 0)
	if event := bench.prompts.last(); event.title != "Rebound" || event.text != "Close-Up is now F18." || event.warn {
		t.Fatalf("%+v", event)
	}
	if bench.rebind.Active() || bench.core.Snapshot().Rebinding || bench.binding(hotkey.CloseUp) != "F18" {
		t.Fatal("state after success")
	}
	if len(bench.saved) == 0 || bench.saved[len(bench.saved)-1].CloseUpKey != "F18" {
		t.Fatal("not persisted")
	}
	// The new key was registered before the old one was released.
	command := strings.Join(bench.native.calls, ",")
	if !strings.HasSuffix(command, "reg F18,unreg F14") {
		t.Fatalf("calls %s", command)
	}
}

func TestRebindEscapeCancels(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.Normal)
	bench.rebind.Captured(hotkey.Cancel, true, 0x1B)
	if event := bench.prompts.last(); event.title != "Rebind cancelled" || event.text != "Normal Zoom stays on F13." {
		t.Fatalf("%+v", event)
	}
	if bench.rebind.Active() || bench.core.Snapshot().Rebinding || bench.binding(hotkey.Normal) != "F13" {
		t.Fatal("state after cancel")
	}
}

func TestRebindUnknownKey(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.Normal)
	bench.rebind.Captured("", false, 0xE8)
	if event := bench.prompts.last(); event.title != "Key not supported" || !event.warn || !strings.Contains(event.text, "0xE8") {
		t.Fatalf("%+v", event)
	}
	if bench.core.Snapshot().Rebinding || bench.binding(hotkey.Normal) != "F13" {
		t.Fatal("state")
	}
}

func TestRebindDuplicateRefused(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.Normal)
	bench.rebind.Captured("F14", true, 0)
	event := bench.prompts.last()
	if event.title != "Rebind failed" || !event.warn || !strings.Contains(event.text, "Normal Zoom stays on F13") {
		t.Fatalf("%+v", event)
	}
	if bench.binding(hotkey.Normal) != "F13" || bench.binding(hotkey.CloseUp) != "F14" {
		t.Fatal("bindings changed")
	}
}

func TestRebindKeyHeldElsewhereKeepsOldBinding(t *testing.T) {
	bench := newShellRig(t)
	bench.native.taken["F19"] = true
	saves := len(bench.saved)
	bench.rebind.Start(hotkey.CloseUp)
	bench.rebind.Captured("F19", true, 0)
	if event := bench.prompts.last(); event.title != "Rebind failed" || !strings.Contains(event.text, "stays on F14") {
		t.Fatalf("%+v", event)
	}
	if bench.binding(hotkey.CloseUp) != "F14" || len(bench.saved) != saves {
		t.Fatal("binding changed or persisted")
	}
	if action, key, ok := bench.table.lookup(bench.table.entries[hotkey.CloseUp].id); !ok || action != hotkey.CloseUp || key != "F14" {
		t.Fatal("old hot key no longer registered")
	}
}

func TestRebindTimeoutAndStaleTimer(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.Normal)
	first := bench.prompts.timers[0]
	bench.rebind.Captured("F20", true, 0) // finishes before the timeout
	bench.rebind.Start(hotkey.CloseUp)    // a second rebind
	first()                               // the first rebind's timer fires late: ignored
	if !bench.rebind.Active() {
		t.Fatal("stale timer cancelled the second rebind")
	}
	bench.prompts.timers[1]()
	if event := bench.prompts.last(); event.title != "Rebind cancelled" || !strings.Contains(event.text, "No key was pressed") {
		t.Fatalf("%+v", event)
	}
	if bench.rebind.Active() || bench.core.Snapshot().Rebinding || bench.binding(hotkey.CloseUp) != "F14" {
		t.Fatal("state after timeout")
	}
}

func TestRebindPromptFailure(t *testing.T) {
	bench := newShellRig(t)
	bench.prompts.promptErr = errors.New("hook refused")
	bench.rebind.Start(hotkey.Normal)
	if bench.rebind.Active() || bench.core.Snapshot().Rebinding || len(bench.prompts.timers) != 0 {
		t.Fatal("rebind started despite prompt failure")
	}
	if event := bench.prompts.last(); event.title != "Rebind failed" || !strings.Contains(event.text, "hook refused") {
		t.Fatalf("%+v", event)
	}
}

func TestRebindStartWhileActiveAndAbort(t *testing.T) {
	bench := newShellRig(t)
	bench.rebind.Start(hotkey.Normal)
	bench.rebind.Start(hotkey.CloseUp) // ignored
	if bench.rebind.action != hotkey.Normal || len(bench.prompts.events) != 1 {
		t.Fatal("second Start not ignored")
	}
	if !bench.rebind.Abort("panel closed") || bench.rebind.Active() || bench.core.Snapshot().Rebinding {
		t.Fatal("abort")
	}
	if bench.rebind.Abort("again") {
		t.Fatal("abort reported active twice")
	}
	bench.rebind.Captured("F20", true, 0) // after abort: ignored
	if bench.binding(hotkey.Normal) != "F13" {
		t.Fatal("key after abort applied")
	}
}

// dispatch

func TestDispatchPressesOrFeedsTheRebind(t *testing.T) {
	bench := newShellRig(t)
	bench.camera.Add("a", "Cam", 4)
	bench.core.Rescan()
	id := bench.table.entries[hotkey.CloseUp].id
	dispatchHotkey(bench.table, bench.rebind, bench.core, id)
	// The connect-time reset to 1x may be superseded by the press; either way
	// the last command is the close-up.
	waitFor(t, func() bool {
		commands := bench.camera.Calls("a")
		return len(commands) > 0 && commands[len(commands)-1] == 4
	})
	before := len(bench.camera.Calls("a"))

	// While rebinding Normal, the hot key for F14 arrives first: it counts as
	// the captured key, so the duplicate is refused rather than zooming.
	bench.rebind.Start(hotkey.Normal)
	dispatchHotkey(bench.table, bench.rebind, bench.core, id)
	if event := bench.prompts.last(); event.title != "Rebind failed" {
		t.Fatalf("%+v", event)
	}
	time.Sleep(20 * time.Millisecond)
	if len(bench.camera.Calls("a")) != before {
		t.Fatal("zoomed during rebind")
	}
	dispatchHotkey(bench.table, bench.rebind, bench.core, 999) // unknown ID: nothing
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(time.Millisecond)
	}
}

// hotkey table

func TestTableReplacesOnlyAfterSuccess(t *testing.T) {
	native := newFakeNative()
	table := newHotkeyTable(native, 1000)
	if err := table.Register(hotkey.Normal, "F13"); err != nil {
		t.Fatal(err)
	}
	if err := table.Register(hotkey.Normal, "F13"); err != nil || len(native.calls) != 1 {
		t.Fatalf("same key re-registered: %v %v", err, native.calls)
	}
	native.taken["F20"] = true
	if err := table.Register(hotkey.Normal, "F20"); !errors.Is(err, hotkey.ErrUnavailable) {
		t.Fatal(err)
	}
	if action, key, ok := table.lookup(table.entries[hotkey.Normal].id); !ok || action != hotkey.Normal || key != "F13" {
		t.Fatal("old registration lost on failure")
	}
	old := table.entries[hotkey.Normal].id
	if err := table.Register(hotkey.Normal, "F16"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := table.lookup(old); ok {
		t.Fatal("old ID still resolves")
	}
	want := "reg F13,reg F20,reg F16,unreg F13"
	if got := strings.Join(native.calls, ","); got != want {
		t.Fatalf("calls %s; want %s", got, want)
	}
	table.Unregister(hotkey.Normal)
	table.Unregister(hotkey.Normal) // no-op
	if len(native.live) != 0 || len(table.byID) != 0 {
		t.Fatal("not released")
	}
}

func TestTableIDsWrapAndSkipLiveOnes(t *testing.T) {
	native := newFakeNative()
	table := newHotkeyTable(native, 3)
	table.Register(hotkey.Normal, "A")  // id 1, stays
	table.Register(hotkey.CloseUp, "B") // id 2
	table.Register(hotkey.CloseUp, "C") // id 3, releases 2
	table.Register(hotkey.CloseUp, "D") // wraps: 1 is live, takes 2
	if table.entries[hotkey.Normal].id != 1 || table.entries[hotkey.CloseUp].id != 2 {
		t.Fatalf("%+v", table.entries)
	}
	if action, _, _ := table.lookup(1); action != hotkey.Normal {
		t.Fatal("live ID reused")
	}
}

func TestRebindSaysWhenItCouldNotBeSaved(t *testing.T) {
	bench := newShellRig(t)
	bench.saveFailure = errors.New("disk full")
	bench.rebind.Start(hotkey.CloseUp)
	bench.rebind.Captured("F18", true, 0)
	if shown := bench.prompts.last(); !shown.warn || !strings.Contains(shown.text, "Close-Up is now F18") || !strings.Contains(shown.text, "not saved") {
		t.Errorf("%+v", shown)
	}
	menu := BuildMenu(bench.core.Snapshot(), StartupState{}, PermissionState{}, MIDIState{})
	found := false
	for _, entry := range menu {
		found = found || strings.HasPrefix(entry.Text, "Settings not saved")
	}
	if !found {
		t.Error("the menu does not mention it")
	}
}
