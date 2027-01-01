// Package mock provides an in-memory camera adapter for tests.
package mock

import (
	"fmt"
	"sync"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/zoom"
)

// Adapter is a controllable fake camera adapter.
type Adapter struct {
	mutex   sync.Mutex
	name    string
	devices map[camera.DeviceID]*state
	order   []camera.DeviceID
	discErr error
	openErr error
	setErr  error
	setHook func(magnification float64) // called inside SetMagnification, before recording
	opens   int
}

type state struct {
	info             camera.DeviceInfo
	maxMagnification float64
	present          bool
	calls            []float64
	current          float64
	open             int
	tracking         []bool // tracking state after each SetTracking / ToggleTracking
	trackOn          bool
	gestures         []bool // gesture state after each ToggleGestures
	gestOn           bool
}

// New returns an empty adapter.
func New(name string) *Adapter {
	return &Adapter{name: name, devices: map[camera.DeviceID]*state{}}
}

// Add registers a connected camera.
func (adapter *Adapter) Add(id, name string, maxMagnification float64) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	deviceID := camera.DeviceID(id)
	if _, ok := adapter.devices[deviceID]; !ok {
		adapter.order = append(adapter.order, deviceID)
	}
	adapter.devices[deviceID] = &state{
		info:             camera.DeviceInfo{ID: deviceID, Name: name, Model: name, Adapter: adapter.name, Zoom: camera.ZoomCapability{MaxMagnification: maxMagnification}},
		maxMagnification: maxMagnification,
		present:          true,
		current:          1,
	}
}

// SetHalfway gives a camera a halfway level (0 removes it).
func (adapter *Adapter) SetHalfway(id string, magnification float64) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	adapter.devices[camera.DeviceID(id)].info.Zoom.HalfwayMagnification = magnification
}

// SetTrackingCapable gives a camera an AI tracking mode (Tracker).
func (adapter *Adapter) SetTrackingCapable(id string, ok bool) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	adapter.devices[camera.DeviceID(id)].info.Zoom.Tracking = ok
}

// TrackingCalls returns the tracking state after each command, in order.
func (adapter *Adapter) TrackingCalls(id string) []bool {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	return append([]bool(nil), adapter.devices[camera.DeviceID(id)].tracking...)
}

// SetGesturesCapable gives a camera switchable gestures, initially on.
func (adapter *Adapter) SetGesturesCapable(id string, ok bool) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	state := adapter.devices[camera.DeviceID(id)]
	state.info.Zoom.Gestures, state.gestOn = ok, ok
}

// GestureCalls returns the gesture state after each toggle, in order.
func (adapter *Adapter) GestureCalls(id string) []bool {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	return append([]bool(nil), adapter.devices[camera.DeviceID(id)].gestures...)
}

// SetPresent simulates unplugging or replugging a camera.
func (adapter *Adapter) SetPresent(id string, present bool) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	adapter.devices[camera.DeviceID(id)].present = present
}

// FailDiscover makes Discover return err (nil clears it).
func (adapter *Adapter) FailDiscover(err error) {
	adapter.mutex.Lock()
	adapter.discErr = err
	adapter.mutex.Unlock()
}

// FailOpen makes Open return err (nil clears it).
func (adapter *Adapter) FailOpen(err error) {
	adapter.mutex.Lock()
	adapter.openErr = err
	adapter.mutex.Unlock()
}

// FailSet makes SetMagnification return err (nil clears it).
func (adapter *Adapter) FailSet(err error) {
	adapter.mutex.Lock()
	adapter.setErr = err
	adapter.mutex.Unlock()
}

// OnSet installs a hook run at the start of every SetMagnification call.
func (adapter *Adapter) OnSet(action func(magnification float64)) {
	adapter.mutex.Lock()
	adapter.setHook = action
	adapter.mutex.Unlock()
}

// Calls returns the magnifications sent to a camera, in order.
func (adapter *Adapter) Calls(id string) []float64 {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	return append([]float64(nil), adapter.devices[camera.DeviceID(id)].calls...)
}

// OpenCount returns how many handles to a camera are open.
func (adapter *Adapter) OpenCount(id string) int {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	return adapter.devices[camera.DeviceID(id)].open
}

// Opens returns the total number of successful Open calls.
func (adapter *Adapter) Opens() int {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	return adapter.opens
}

func (adapter *Adapter) Name() string { return adapter.name }

func (adapter *Adapter) Discover() ([]camera.DeviceInfo, error) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	if adapter.discErr != nil {
		return nil, adapter.discErr
	}
	var found []camera.DeviceInfo
	for _, id := range adapter.order {
		if state := adapter.devices[id]; state.present {
			found = append(found, state.info)
		}
	}
	return found, nil
}

func (adapter *Adapter) Open(id camera.DeviceID) (camera.Device, error) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	if adapter.openErr != nil {
		return nil, adapter.openErr
	}
	state, ok := adapter.devices[id]
	if !ok || !state.present {
		return nil, fmt.Errorf("%s: %w", id, camera.ErrNotFound)
	}
	state.open++
	adapter.opens++
	return &device{adapter: adapter, shared: state}, nil
}

type device struct {
	adapter *Adapter
	shared  *state
	closed  bool
}

func (opened *device) Info() camera.DeviceInfo { return opened.shared.info }

func (opened *device) Capability() camera.ZoomCapability {
	capability := opened.shared.info.Zoom
	capability.Description = "mock"
	return capability
}

func (opened *device) SetMagnification(magnification float64) error {
	opened.adapter.mutex.Lock()
	hook := opened.adapter.setHook
	opened.adapter.mutex.Unlock()
	if hook != nil {
		hook(magnification)
	}
	opened.adapter.mutex.Lock()
	defer opened.adapter.mutex.Unlock()
	if opened.closed {
		return camera.ErrClosed
	}
	if !opened.shared.present {
		return fmt.Errorf("%s: %w", opened.shared.info.ID, camera.ErrNotFound)
	}
	if opened.adapter.setErr != nil {
		return opened.adapter.setErr
	}
	magnification = zoom.Clamp(magnification, opened.shared.maxMagnification)
	opened.shared.calls = append(opened.shared.calls, magnification)
	opened.shared.current = magnification
	return nil
}

// SetTracking implements camera.Tracker for cameras given tracking.
func (opened *device) SetTracking(on bool) error {
	opened.adapter.mutex.Lock()
	defer opened.adapter.mutex.Unlock()
	if opened.closed {
		return camera.ErrClosed
	}
	if !opened.shared.info.Zoom.Tracking {
		return camera.ErrUnsupported
	}
	opened.shared.trackOn = on
	opened.shared.tracking = append(opened.shared.tracking, on)
	return nil
}

// ToggleTracking implements camera.Tracker: flips the mock's state.
func (opened *device) ToggleTracking() (bool, error) {
	opened.adapter.mutex.Lock()
	on := !opened.shared.trackOn
	opened.adapter.mutex.Unlock()
	return on, opened.SetTracking(on)
}

// ToggleGestures implements camera.GestureController.
func (opened *device) ToggleGestures() (bool, error) {
	opened.adapter.mutex.Lock()
	defer opened.adapter.mutex.Unlock()
	if opened.closed {
		return false, camera.ErrClosed
	}
	if !opened.shared.info.Zoom.Gestures {
		return false, camera.ErrUnsupported
	}
	opened.shared.gestOn = !opened.shared.gestOn
	opened.shared.gestures = append(opened.shared.gestures, opened.shared.gestOn)
	return opened.shared.gestOn, nil
}

// SetTrackingState sets whether a camera is currently tracking, as if the
// camera had changed mode by itself.
func (adapter *Adapter) SetTrackingState(id string, on bool) {
	adapter.mutex.Lock()
	defer adapter.mutex.Unlock()
	adapter.devices[camera.DeviceID(id)].trackOn = on
}

func (opened *device) Magnification() (float64, error) {
	opened.adapter.mutex.Lock()
	defer opened.adapter.mutex.Unlock()
	return opened.shared.current, nil
}

func (opened *device) Close() error {
	opened.adapter.mutex.Lock()
	defer opened.adapter.mutex.Unlock()
	if !opened.closed {
		opened.closed = true
		opened.shared.open--
	}
	return nil
}
