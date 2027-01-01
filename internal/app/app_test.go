package app

import (
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/mock"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/settings"
)

type fakeReg struct {
	mutex sync.Mutex
	keys  map[hotkey.Action]hotkey.Key
	taken map[hotkey.Key]bool
	calls int
}

func newRegistrar() *fakeReg {
	return &fakeReg{keys: map[hotkey.Action]hotkey.Key{}, taken: map[hotkey.Key]bool{}}
}

func (registrar *fakeReg) Register(action hotkey.Action, key hotkey.Key) error {
	registrar.mutex.Lock()
	defer registrar.mutex.Unlock()
	registrar.calls++
	if registrar.taken[key] {
		return hotkey.ErrUnavailable
	}
	registrar.keys[action] = key
	return nil
}

func (registrar *fakeReg) Unregister(action hotkey.Action) {
	registrar.mutex.Lock()
	defer registrar.mutex.Unlock()
	delete(registrar.keys, action)
}

func (registrar *fakeReg) registered(action hotkey.Action) (hotkey.Key, bool) {
	registrar.mutex.Lock()
	defer registrar.mutex.Unlock()
	key, ok := registrar.keys[action]
	return key, ok
}

type fakeStore struct {
	mutex sync.Mutex
	saved []settings.Settings
}

func (store *fakeStore) Save(saved settings.Settings) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.saved = append(store.saved, saved.Clone())
	return nil
}

func (store *fakeStore) last() (settings.Settings, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if len(store.saved) == 0 {
		return settings.Settings{}, false
	}
	return store.saved[len(store.saved)-1], true
}

type rig struct {
	t         *testing.T
	camera    *mock.Adapter
	registrar *fakeReg
	store     *fakeStore
	core      *Core
}

func newRig(t *testing.T, loaded settings.Settings) *rig {
	bench := &rig{t: t, camera: mock.New("mock"), registrar: newRegistrar(), store: &fakeStore{}}
	bench.core = New(Options{Adapters: []camera.Adapter{bench.camera}, Registrar: bench.registrar, Store: bench.store, Settings: loaded})
	t.Cleanup(bench.core.Shutdown)
	return bench
}

// waitCalls waits until the camera has received want commands.
func (bench *rig) waitCalls(id string, want []float64) {
	bench.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		got := bench.camera.Calls(id)
		if len(got) == len(want) {
			for i := range got {
				if got[i] != want[i] {
					bench.t.Fatalf("calls %v; want %v", got, want)
				}
			}
			return
		}
		if len(got) > len(want) || time.Now().After(deadline) {
			bench.t.Fatalf("calls %v; want %v", got, want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestAutoSelectsOnlyCameraAndPersists(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Rescan()
	snapshot := bench.core.Snapshot()
	if snapshot.Status != StatusConnected || snapshot.Selected.ID != "a" {
		t.Fatalf("%+v", snapshot)
	}
	if loaded, ok := bench.store.last(); !ok || loaded.PreferredCamera != "a" {
		t.Fatal("preferred camera not persisted")
	}
	bench.waitCalls("a", []float64{1}) // reset to normal on connect
}

func TestMultipleCamerasNeedSelection(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.camera.Add("b", "Cam B", 4)
	bench.core.Rescan()
	if snapshot := bench.core.Snapshot(); snapshot.Status != StatusSelectCamera || len(snapshot.Cameras) != 2 {
		t.Fatalf("%+v", snapshot)
	}
	bench.core.SelectCamera("b")
	bench.core.Rescan()
	if snapshot := bench.core.Snapshot(); snapshot.Status != StatusConnected || snapshot.Selected.ID != "b" {
		t.Fatalf("%+v", snapshot)
	}
	bench.waitCalls("b", []float64{1})
	bench.core.Press(hotkey.CloseUp)
	bench.waitCalls("b", []float64{1, 4})
}

func TestCloseUpDefaultsToMaxAndNormalTo1(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	bench.core.Press(hotkey.CloseUp)
	bench.waitCalls("a", []float64{1, 2})
	bench.core.Press(hotkey.Normal)
	bench.waitCalls("a", []float64{1, 2, 1})
}

func TestZoomOverrides(t *testing.T) {
	loaded := settings.Defaults()
	loaded.CloseUpZoom = 3
	loaded.CameraZoom["b"] = settings.ZoomOverride{CloseUp: 1.5, Normal: 1.2}
	bench := newRig(t, loaded)
	bench.camera.Add("a", "Cam A", 2)
	bench.camera.Add("b", "Cam B", 4)
	bench.core.SelectCamera("a")
	bench.core.Rescan()
	if magnification, _ := bench.core.Target(hotkey.CloseUp); magnification != 2 { // 3 clamped to camera max
		t.Fatalf("a close-up %v", magnification)
	}
	bench.core.SelectCamera("b")
	bench.core.Rescan()
	if magnification, _ := bench.core.Target(hotkey.CloseUp); magnification != 1.5 {
		t.Fatalf("b close-up %v", magnification)
	}
	if magnification, _ := bench.core.Target(hotkey.Normal); magnification != 1.2 {
		t.Fatalf("b normal %v", magnification)
	}
}

func TestDisconnectDoesNotSwitchAndReconnects(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Rescan()
	bench.camera.Add("b", "Cam B", 4)
	bench.camera.SetPresent("a", false)
	bench.core.Rescan()
	snapshot := bench.core.Snapshot()
	if snapshot.Status != StatusWaiting || snapshot.Selected.ID != "a" {
		t.Fatalf("switched or wrong status: %+v", snapshot)
	}
	if bench.camera.OpenCount("a") != 0 || bench.camera.OpenCount("b") != 0 {
		t.Fatal("handles not released / wrong camera opened")
	}
	bench.core.Press(hotkey.CloseUp) // ignored, must not panic
	bench.camera.SetPresent("a", true)
	bench.core.Rescan()
	if snapshot := bench.core.Snapshot(); snapshot.Status != StatusConnected || snapshot.Selected.ID != "a" {
		t.Fatalf("%+v", snapshot)
	}
}

func TestCommandFailureReopens(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	bench.camera.FailSet(errors.New("gone"))
	bench.core.Press(hotkey.CloseUp)
	deadline := time.Now().Add(2 * time.Second)
	for bench.core.Snapshot().Status != StatusError {
		if time.Now().After(deadline) {
			t.Fatal("no error status")
		}
		time.Sleep(time.Millisecond)
	}
	bench.camera.FailSet(nil)
	bench.core.Rescan()
	if snapshot := bench.core.Snapshot(); snapshot.Status != StatusConnected {
		t.Fatalf("%+v", snapshot)
	}
	if bench.camera.Opens() != 2 || bench.camera.OpenCount("a") != 1 {
		t.Fatalf("opens %d open %d", bench.camera.Opens(), bench.camera.OpenCount("a"))
	}
}

func TestOpenErrorReported(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.camera.FailOpen(camera.ErrZoomUnsupported)
	bench.core.Rescan()
	if snapshot := bench.core.Snapshot(); snapshot.Status != StatusError || snapshot.Detail == "" {
		t.Fatalf("%+v", snapshot)
	}
}

func TestLaterCommandSupersedesPending(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 4)
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	gate := make(chan struct{})
	entered := make(chan struct{}, 10)
	bench.camera.OnSet(func(float64) { entered <- struct{}{}; <-gate })
	bench.core.Press(hotkey.CloseUp) // worker blocks inside this command
	<-entered
	bench.core.Press(hotkey.Normal)  // pending...
	bench.core.Press(hotkey.CloseUp) // ...superseded by this
	bench.camera.OnSet(nil)
	close(gate)
	bench.waitCalls("a", []float64{1, 4, 4})
}

func TestStartRegistersAndShutdownUnregisters(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	if err := bench.core.Start(); err != nil {
		t.Fatal(err)
	}
	if key, _ := bench.registrar.registered(hotkey.CloseUp); key != "F14" {
		t.Fatal("close-up not registered")
	}
	bench.core.Shutdown()
	if _, ok := bench.registrar.registered(hotkey.Normal); ok {
		t.Fatal("still registered")
	}
}

func TestStartReportsUnavailableKey(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.registrar.taken["F13"] = true
	if err := bench.core.Start(); !errors.Is(err, hotkey.ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
	if bench.core.Snapshot().HotkeyProblem == "" {
		t.Fatal("problem not surfaced")
	}
}

func TestDisableEnable(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Start()
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	bench.core.SetEnabled(false)
	if _, ok := bench.registrar.registered(hotkey.Normal); ok {
		t.Fatal("still registered")
	}
	bench.core.Press(hotkey.CloseUp)
	time.Sleep(20 * time.Millisecond)
	bench.waitCalls("a", []float64{1})
	if loaded, _ := bench.store.last(); loaded.HotkeysEnabled {
		t.Fatal("disabled state not persisted")
	}
	bench.core.SetEnabled(true)
	if key, _ := bench.registrar.registered(hotkey.Normal); key != "F13" {
		t.Fatal("not re-registered")
	}
	bench.core.Press(hotkey.CloseUp)
	bench.waitCalls("a", []float64{1, 2})
}

func TestRebindSuccessPersists(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.core.Start()
	bench.core.BeginRebind(hotkey.CloseUp)
	if !bench.core.Snapshot().Rebinding {
		t.Fatal("not rebinding")
	}
	if err := bench.core.CompleteRebind("F20"); err != nil {
		t.Fatal(err)
	}
	if key, _ := bench.registrar.registered(hotkey.CloseUp); key != "F20" {
		t.Fatal("not registered")
	}
	if loaded, _ := bench.store.last(); loaded.CloseUpKey != "F20" || loaded.NormalKey != "F13" {
		t.Fatalf("persisted %+v", loaded)
	}
	if bench.core.Snapshot().Rebinding {
		t.Fatal("still rebinding")
	}
}

func TestRebindDuplicateRejected(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.core.Start()
	bench.core.BeginRebind(hotkey.CloseUp)
	if err := bench.core.CompleteRebind("F13"); !errors.Is(err, hotkey.ErrDuplicate) {
		t.Fatalf("got %v", err)
	}
	if key, _ := bench.registrar.registered(hotkey.CloseUp); key != "F14" {
		t.Fatal("previous binding lost")
	}
	if _, ok := bench.store.last(); ok {
		t.Fatal("persisted after rejection")
	}
}

func TestRebindRegistrationFailureKeepsOld(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.core.Start()
	bench.registrar.taken["F22"] = true
	bench.core.BeginRebind(hotkey.Normal)
	if err := bench.core.CompleteRebind("F22"); !errors.Is(err, hotkey.ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
	if key, _ := bench.registrar.registered(hotkey.Normal); key != "F13" {
		t.Fatal("previous binding lost")
	}
	if bench.core.Settings().NormalKey != "F13" {
		t.Fatal("settings changed")
	}
	if _, ok := bench.store.last(); ok {
		t.Fatal("persisted after failure")
	}
}

func TestRebindCancel(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.core.Start()
	bench.core.BeginRebind(hotkey.Normal)
	bench.core.CancelRebind()
	if err := bench.core.CompleteRebind("F20"); err == nil {
		t.Fatal("completed after cancel")
	}
	if bench.core.Settings().NormalKey != "F13" {
		t.Fatal("changed")
	}
}

func TestRebindWhileDisabledTestsAvailabilityOnly(t *testing.T) {
	loaded := settings.Defaults()
	loaded.HotkeysEnabled = false
	bench := newRig(t, loaded)
	bench.core.Start()
	bench.core.BeginRebind(hotkey.Normal)
	if err := bench.core.CompleteRebind("F19"); err != nil {
		t.Fatal(err)
	}
	if _, ok := bench.registrar.registered(hotkey.Normal); ok {
		t.Fatal("registered while disabled")
	}
	if bench.core.Settings().NormalKey != "F19" {
		t.Fatal("not saved")
	}
}

func TestPressIgnoredWhileRebinding(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 2)
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	bench.core.BeginRebind(hotkey.Normal)
	bench.core.Press(hotkey.CloseUp)
	time.Sleep(20 * time.Millisecond)
	bench.waitCalls("a", []float64{1})
}

func TestMonitorTriggerAndShutdownReleases(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.core.Start()
	bench.camera.Add("a", "Cam A", 2)
	bench.core.TriggerRescan()
	deadline := time.Now().Add(2 * time.Second)
	for bench.core.Snapshot().Status != StatusConnected {
		if time.Now().After(deadline) {
			t.Fatal("not connected")
		}
		time.Sleep(time.Millisecond)
	}
	bench.core.Shutdown()
	if bench.camera.OpenCount("a") != 0 {
		t.Fatal("camera not released")
	}
}

func levels(snapshot Snapshot) map[hotkey.Action]float64 {
	magnification := map[hotkey.Action]float64{}
	for _, entry := range snapshot.Actions {
		magnification[entry.Action] = entry.Magnification
	}
	return magnification
}

func TestHalfwayOnlyForCamerasThatHaveIt(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "PowerConf-like", 4)
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetHalfway("b", 2)
	bench.core.Start()
	bench.core.SelectCamera("a")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	if levels := levels(bench.core.Snapshot()); len(levels) != 2 || levels[hotkey.Normal] != 1 || levels[hotkey.CloseUp] != 4 {
		t.Fatalf("camera a levels %v", levels)
	}
	if _, ok := bench.registrar.registered(hotkey.Halfway); ok {
		t.Fatal("halfway registered for a camera without it")
	}
	bench.core.Press(hotkey.Halfway) // not offered: ignored
	bench.waitCalls("a", []float64{1})

	bench.core.SelectCamera("b")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	snapshot := bench.core.Snapshot()
	if levels := levels(snapshot); len(levels) != 3 || levels[hotkey.Halfway] != 2 || levels[hotkey.CloseUp] != 4 {
		t.Fatalf("camera b levels %v", levels)
	}
	if snapshot.Actions[1].Action != hotkey.Halfway {
		t.Fatalf("order %+v", snapshot.Actions)
	}
	if key, ok := bench.registrar.registered(hotkey.Halfway); !ok || key != "F15" {
		t.Fatal("halfway not registered for camera b")
	}
	bench.waitCalls("b", []float64{1})
	bench.core.Press(hotkey.Halfway)
	bench.waitCalls("b", []float64{1, 2})

	bench.core.SelectCamera("a")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	if _, ok := bench.registrar.registered(hotkey.Halfway); ok {
		t.Fatal("halfway still registered after switching back")
	}
}

func TestHalfwayOverrides(t *testing.T) {
	loaded := settings.Defaults()
	loaded.HalfwayZoom = 3
	loaded.CameraZoom["b"] = settings.ZoomOverride{Halfway: 1.5}
	bench := newRig(t, loaded)
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetHalfway("b", 2)
	bench.core.Rescan()
	if levels := levels(bench.core.Snapshot()); levels[hotkey.Halfway] != 1.5 {
		t.Fatalf("per-camera override: %v", levels)
	}
	bench.waitCalls("b", []float64{1})
	bench.core.Press(hotkey.Halfway)
	bench.waitCalls("b", []float64{1, 1.5})
}

func TestHalfwayLevelsKnownWhileDisconnected(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetHalfway("b", 2)
	bench.core.Rescan()
	bench.camera.SetPresent("b", false)
	bench.core.Rescan()
	snapshot := bench.core.Snapshot()
	if snapshot.Status != StatusWaiting || levels(snapshot)[hotkey.Halfway] != 2 {
		t.Fatalf("%v %v", snapshot.Status, levels(snapshot))
	}
}

func TestRebindHalfwayWithoutHalfwayCameraOnlyTests(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "PowerConf-like", 4)
	bench.core.Start()
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	bench.core.BeginRebind(hotkey.Halfway)
	if err := bench.core.CompleteRebind("F18"); err != nil {
		t.Fatal(err)
	}
	if _, ok := bench.registrar.registered(hotkey.Halfway); ok {
		t.Fatal("halfway left registered on a camera without it")
	}
	if loaded, _ := bench.store.last(); loaded.HalfwayKey != "F18" {
		t.Fatalf("not saved: %+v", loaded)
	}
	bench.core.BeginRebind(hotkey.Normal)
	if err := bench.core.CompleteRebind("F18"); !errors.Is(err, hotkey.ErrDuplicate) {
		t.Fatalf("duplicate with halfway accepted: %v", err)
	}
}

func TestDisabledRegistersNothingEvenWithHalfway(t *testing.T) {
	loaded := settings.Defaults()
	loaded.HotkeysEnabled = false
	bench := newRig(t, loaded)
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetHalfway("b", 2)
	bench.core.Start()
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	for _, action := range hotkey.Actions {
		if _, ok := bench.registrar.registered(action); ok {
			t.Fatalf("%s registered while disabled", action)
		}
	}
	bench.core.SetEnabled(true)
	if key, _ := bench.registrar.registered(hotkey.Halfway); key != "F15" {
		t.Fatal("halfway not registered on enable")
	}
}

func TestMIDIBindingFreesKeyAndPresses(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "Cam A", 4)
	bench.core.Start()
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	bench.waitCalls("a", []float64{1})
	bench.core.BeginRebind(hotkey.CloseUp)
	if !bench.core.Rebinding() {
		t.Fatal("Rebinding false")
	}
	if err := bench.core.CompleteRebind("MIDI CC 1/32"); err != nil {
		t.Fatal(err)
	}
	if _, ok := bench.registrar.registered(hotkey.CloseUp); ok {
		t.Fatal("close-up key still registered after binding MIDI")
	}
	if loaded, _ := bench.store.last(); loaded.CloseUpKey != "MIDI CC 1/32" {
		t.Fatalf("not saved: %+v", loaded)
	}
	bench.core.SyncHotkeys()
	if _, ok := bench.registrar.registered(hotkey.CloseUp); ok {
		t.Fatal("sync registered a MIDI-bound action")
	}
	if !bench.core.PressBinding("MIDI CC 1/32") {
		t.Fatal("binding not found")
	}
	bench.waitCalls("a", []float64{1, 4})
	if bench.core.PressBinding("MIDI CC 1/33") {
		t.Fatal("unbound trigger pressed something")
	}

	// Back to a key: registered again.
	bench.core.BeginRebind(hotkey.CloseUp)
	if err := bench.core.CompleteRebind("F14"); err != nil {
		t.Fatal(err)
	}
	if key, ok := bench.registrar.registered(hotkey.CloseUp); !ok || key != "F14" {
		t.Fatal("key not registered after rebinding from MIDI")
	}
}

func TestMIDIPressGatedLikeKeys(t *testing.T) {
	loaded := settings.Defaults()
	loaded.CloseUpKey = "MIDI CC 1/32"
	bench := newRig(t, loaded)
	bench.camera.Add("a", "Cam A", 4)
	bench.core.Rescan()
	bench.waitCalls("a", []float64{1})
	bench.core.SetEnabled(false)
	bench.core.PressBinding("MIDI CC 1/32")
	bench.core.SetEnabled(true)
	bench.core.BeginRebind(hotkey.Normal)
	bench.core.PressBinding("MIDI CC 1/32") // ignored while rebinding
	bench.core.CancelRebind()
	time.Sleep(20 * time.Millisecond)
	bench.waitCalls("a", []float64{1})
}

func waitTracking(t *testing.T, bench *rig, id string, expected int) []bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if calls := bench.camera.TrackingCalls(id); len(calls) >= expected {
			return calls
		}
		if time.Now().After(deadline) {
			t.Fatalf("tracking calls %v; want %d", bench.camera.TrackingCalls(id), expected)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTrackingOnlyForCamerasThatCanTrack(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "PowerConf-like", 4)
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetHalfway("b", 2)
	bench.camera.SetTrackingCapable("b", true)
	bench.core.Start()
	bench.core.SelectCamera("a")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	if _, ok := levels(bench.core.Snapshot())[hotkey.Tracking]; ok {
		t.Fatal("tracking offered for a camera without it")
	}
	if _, ok := bench.registrar.registered(hotkey.Tracking); ok {
		t.Fatal("F16 registered for a camera without tracking")
	}
	bench.core.Press(hotkey.Tracking) // ignored

	bench.core.SelectCamera("b")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	snapshot := bench.core.Snapshot()
	last := snapshot.Actions[len(snapshot.Actions)-1]
	if last.Action != hotkey.Tracking || last.Magnification != 0 || len(snapshot.Actions) != 4 {
		t.Fatalf("actions %+v", snapshot.Actions)
	}
	if key, ok := bench.registrar.registered(hotkey.Tracking); !ok || key != "F16" {
		t.Fatal("F16 not registered for a tracking camera")
	}
	bench.core.Press(hotkey.Tracking) // off -> on
	if calls := waitTracking(t, bench, "b", 1); !calls[0] {
		t.Fatalf("first press: tracking %v", calls[0])
	}
	bench.core.Press(hotkey.Tracking) // on -> off
	if calls := waitTracking(t, bench, "b", 2); calls[1] {
		t.Fatal("second press didn't turn tracking off")
	}
	// The camera drops tracking by itself; the next press reads that and
	// turns it on, rather than toggling a stale state off.
	bench.core.Press(hotkey.Tracking) // off -> on
	waitTracking(t, bench, "b", 3)
	bench.camera.SetTrackingState("b", false)
	bench.core.Press(hotkey.Tracking)
	if calls := waitTracking(t, bench, "b", 4); !calls[3] {
		t.Fatal("press after the camera changed mode by itself went the wrong way")
	}
	if len(bench.camera.TrackingCalls("a")) != 0 {
		t.Fatal("tracking sent to the camera without it")
	}
}

// Tracking and zoom have separate slots: a zoom press while a tracking
// press is pending doesn't cancel it, and vice versa.
func TestTrackingAndZoomDontSupersedeEachOther(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetTrackingCapable("b", true)
	bench.core.Rescan()
	bench.waitCalls("b", []float64{1})
	gate := make(chan struct{})
	entered := make(chan struct{}, 10)
	bench.camera.OnSet(func(float64) { entered <- struct{}{}; <-gate })
	bench.core.Press(hotkey.CloseUp) // worker blocks inside this zoom
	<-entered
	bench.core.Press(hotkey.Tracking) // pending
	bench.core.Press(hotkey.Normal)   // pending zoom: must not cancel tracking
	bench.camera.OnSet(nil)
	close(gate)
	bench.waitCalls("b", []float64{1, 4, 1})
	waitTracking(t, bench, "b", 1)
}

func TestGesturesToggleOnlyWhereSupported(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.camera.Add("a", "PowerConf-like", 4)
	bench.camera.Add("b", "Insta360-like", 4)
	bench.camera.SetTrackingCapable("b", true)
	bench.camera.SetGesturesCapable("b", true)
	bench.core.Start()
	bench.core.SelectCamera("a")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	if _, ok := bench.registrar.registered(hotkey.Gestures); ok {
		t.Fatal("F17 registered for a camera without gestures")
	}
	bench.core.SelectCamera("b")
	bench.core.Rescan()
	bench.core.SyncHotkeys()
	if key, ok := bench.registrar.registered(hotkey.Gestures); !ok || key != "F17" {
		t.Fatal("F17 not registered for a gesture camera")
	}
	snapshot := bench.core.Snapshot()
	if last := snapshot.Actions[len(snapshot.Actions)-1]; last.Action != hotkey.Gestures || last.Magnification != 0 {
		t.Fatalf("actions %+v", snapshot.Actions)
	}
	bench.core.Press(hotkey.Gestures) // on (mock default) -> off
	bench.core.Press(hotkey.Tracking) // separate slot: neither cancels the other
	deadline := time.Now().Add(2 * time.Second)
	for len(bench.camera.GestureCalls("b")) < 1 || len(bench.camera.TrackingCalls("b")) < 1 {
		if time.Now().After(deadline) {
			t.Fatalf("gestures %v tracking %v", bench.camera.GestureCalls("b"), bench.camera.TrackingCalls("b"))
		}
		time.Sleep(time.Millisecond)
	}
	if bench.camera.GestureCalls("b")[0] {
		t.Fatal("first gesture press didn't switch gestures off")
	}
}

type countingWriter struct {
	mutex sync.Mutex
	text  strings.Builder
}

func (writer *countingWriter) Write(line []byte) (int, error) {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return writer.text.Write(line)
}

func (writer *countingWriter) count(phrase string) int {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()
	return strings.Count(writer.text.String(), phrase)
}

// A camera that opens but refuses every command is retried with growing pauses
// and logged once, then works again by itself when it recovers (DCU-018).
func TestRefusingCameraIsRetriedWithPauses(t *testing.T) {
	adapter, logged := mock.New("mock"), &countingWriter{}
	adapter.Add("a", "Cam A", 4)
	adapter.FailSet(errors.New("refused"))
	core := New(Options{Adapters: []camera.Adapter{adapter}, Registrar: newRegistrar(), Store: &fakeStore{},
		Settings: settings.Defaults(), Logger: log.New(logged, "", 0), RetryDelay: 20 * time.Millisecond})
	defer core.Shutdown()
	core.Start()
	time.Sleep(200 * time.Millisecond) // pauses of 20, 40, 80, 160
	if opens := adapter.Opens(); opens < 2 || opens > 6 {
		t.Errorf("opened %d times in 200 ms; want a few, with growing pauses", opens)
	}
	if lines := logged.count("refused"); lines != 1 {
		t.Errorf("failure logged %d times; want once", lines)
	}
	adapter.FailSet(nil)
	deadline := time.Now().Add(2 * time.Second)
	for len(adapter.Calls("a")) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("not used again after recovering")
		}
		time.Sleep(time.Millisecond)
	}
}

// Rebinding to the key already bound takes the key if it is free now, and says
// so if it is not (DCU-031).
func TestRebindToTheSameKeyRegistersIt(t *testing.T) {
	bench := newRig(t, settings.Defaults())
	bench.registrar.taken["F14"] = true
	bench.core.Start()
	bench.core.BeginRebind(hotkey.CloseUp)
	if err := bench.core.CompleteRebind("F14"); !errors.Is(err, hotkey.ErrUnavailable) {
		t.Errorf("still taken: got %v; want unavailable", err)
	}
	bench.registrar.taken["F14"] = false // the other application has let go
	bench.core.BeginRebind(hotkey.CloseUp)
	if err := bench.core.CompleteRebind("F14"); err != nil {
		t.Errorf("now free: %v", err)
	}
	if key, registered := bench.registrar.registered(hotkey.CloseUp); !registered || key != "F14" {
		t.Errorf("registered %v %q; want F14", registered, key)
	}
	if problem := bench.core.Snapshot().HotkeyProblem; problem != "" {
		t.Errorf("problem still shown: %s", problem)
	}
}

type failingStore struct{ failure error }

func (store *failingStore) Save(settings.Settings) error { return store.failure }

// Settings that could not be saved still apply, and the problem is shown until a
// save works (DCU-032).
func TestUnsavedSettingsAreReported(t *testing.T) {
	store := &failingStore{failure: errors.New("disk full")}
	core := New(Options{Registrar: newRegistrar(), Store: store, Settings: settings.Defaults()})
	defer core.Shutdown()
	core.Start()
	core.BeginRebind(hotkey.CloseUp)
	if err := core.CompleteRebind("F18"); err != nil {
		t.Fatal(err)
	}
	if shown := core.Snapshot(); shown.Bindings.CloseUp != "F18" || !strings.Contains(shown.SaveProblem, "disk full") {
		t.Errorf("binding %s, problem %q", shown.Bindings.CloseUp, shown.SaveProblem)
	}
	store.failure = nil
	core.SetEnabled(false)
	if problem := core.Snapshot().SaveProblem; problem != "" {
		t.Errorf("still shown after a save worked: %s", problem)
	}
}
