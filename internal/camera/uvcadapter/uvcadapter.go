// Package uvcadapter implements camera.Adapter for cameras whose zoom is
// reachable through the standard UVC zoom control, for a fixed set of models.
package uvcadapter

import (
	"fmt"
	"sync"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/uvc"
	"github.com/thescottbot/punchline/internal/zoom"
)

// Model is a supported camera model.
type Model struct {
	Name                string
	VendorID, ProductID uint16
	// MaxMagnification is the magnification at the top of the device's raw
	// zoom range. UVC does not report it, so it is known per model.
	MaxMagnification float64
	// HalfwayMagnification is an optional intermediate level (0 = none),
	// for cameras whose full close-up is too much for some uses.
	HalfwayMagnification float64
	// Tracking, if set, is the vendor control that switches AI tracking.
	Tracking *VendorMode
	// Gestures, if set, is the vendor control that enables hand gestures.
	Gestures *VendorBitmask
}

// VendorBitmask is a vendor extension unit control whose first byte holds
// one enable bit per feature (e.g. per hand gesture). All is every bit the
// model knows; 0 means everything off.
type VendorBitmask struct {
	GUID     string
	Selector uint8
	All      byte
}

// VendorMode is a vendor extension unit control whose first two bytes
// select the camera's mode. Setting a mode is a read-modify-write of the
// whole control at its exact length, so the rest of it (live state) is kept.
type VendorMode struct {
	GUID      string  // extension unit GUID
	Selector  uint8   // control selector
	On, Off   [2]byte // bytes 0-1 for tracking on / off
	Switching byte    // byte 0 while a mode change is in progress
}

// capability is what the model offers on this platform. Tracking and gestures
// need vendor controls, which not every platform's backend can reach.
func (adapter *Adapter) capability(model Model) camera.ZoomCapability {
	vendorControls := false
	if backend, ok := adapter.backend.(uvc.VendorControlBackend); ok {
		vendorControls = backend.SupportsVendorControls()
	}
	return camera.ZoomCapability{
		MaxMagnification:     model.MaxMagnification,
		HalfwayMagnification: model.HalfwayMagnification,
		Tracking:             vendorControls && model.Tracking != nil,
		Gestures:             vendorControls && model.Gestures != nil,
	}
}

// Adapter discovers and opens the listed models through a uvc.Backend.
type Adapter struct {
	name    string
	backend uvc.Backend
	models  []Model
}

// New returns an adapter named name for the given models.
func New(name string, backend uvc.Backend, models ...Model) *Adapter {
	return &Adapter{name: name, backend: backend, models: models}
}

func (adapter *Adapter) Name() string { return adapter.name }

func (adapter *Adapter) match(node uvc.Node) (Model, bool) {
	for _, model := range adapter.models {
		if node.VendorID == model.VendorID && node.ProductID == model.ProductID {
			return model, true
		}
	}
	return Model{}, false
}

func (adapter *Adapter) id(node uvc.Node) camera.DeviceID {
	return camera.DeviceID(adapter.name + ":" + node.StableID)
}

type found struct {
	node  uvc.Node
	model Model
	info  camera.DeviceInfo
}

func (adapter *Adapter) scan() ([]found, error) {
	nodes, err := adapter.backend.Enumerate()
	if err != nil {
		return nil, err
	}
	var matches []found
	count := map[string]int{}
	for _, node := range nodes {
		model, ok := adapter.match(node)
		if !ok {
			continue
		}
		count[model.Name]++
		name := model.Name
		if count[model.Name] > 1 {
			name = fmt.Sprintf("%s (%d)", model.Name, count[model.Name])
		}
		info := camera.DeviceInfo{ID: adapter.id(node), Name: name, Model: model.Name, Adapter: adapter.name, Zoom: adapter.capability(model), Attachment: node.Path}
		if node.PortID != "" {
			info.PortID = camera.DeviceID(adapter.name + ":" + node.PortID)
		}
		matches = append(matches, found{node, model, info})
	}
	return matches, nil
}

func (adapter *Adapter) Discover() ([]camera.DeviceInfo, error) {
	matches, err := adapter.scan()
	if err != nil {
		return nil, err
	}
	found := make([]camera.DeviceInfo, len(matches))
	for i, match := range matches {
		found[i] = match.info
	}
	return found, nil
}

func (adapter *Adapter) Open(id camera.DeviceID) (camera.Device, error) {
	matches, err := adapter.scan()
	if err != nil {
		return nil, err
	}
	for _, match := range matches {
		if match.info.ID != id {
			continue
		}
		model, info := match.model, match.info
		control, err := adapter.backend.Open(match.node.Path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", model.Name, err)
		}
		advertised, err := control.ZoomRange()
		limits := zoom.Range(advertised)
		if err != nil || !limits.Valid() {
			control.Close()
			return nil, fmt.Errorf("%s: %w (range %+v, %v)", model.Name, camera.ErrZoomUnsupported, advertised, err)
		}
		return &device{info: info, model: model, control: control, limits: limits}, nil
	}
	return nil, fmt.Errorf("%s: %w", id, camera.ErrNotFound)
}

type device struct {
	mutex    sync.Mutex
	info     camera.DeviceInfo
	model    Model
	control  uvc.Control
	limits   zoom.Range
	units    map[string]uint8 // vendor extension units by GUID, found on first use
	gestures byte             // gesture bits to restore when switching gestures on
}

func (opened *device) Info() camera.DeviceInfo { return opened.info }

func (opened *device) Capability() camera.ZoomCapability {
	capability := opened.info.Zoom // the same answer as at discovery
	capability.Description = fmt.Sprintf("UVC zoom raw %d..%d step %d default %d = 1x..%gx",
		opened.limits.Min, opened.limits.Max, opened.limits.Step, opened.limits.Default, opened.model.MaxMagnification)
	if capability.HalfwayMagnification > 0 {
		capability.Description += fmt.Sprintf(", halfway %gx", capability.HalfwayMagnification)
	}
	return capability
}

func (opened *device) SetMagnification(magnification float64) error {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	return opened.control.SetZoom(zoom.ToRaw(magnification, opened.model.MaxMagnification, opened.limits))
}

func (opened *device) Magnification() (float64, error) {
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	value, err := opened.control.Zoom()
	if err != nil {
		return 0, err
	}
	return zoom.FromRaw(value, opened.model.MaxMagnification, opened.limits), nil
}

// SetTracking sets the model's vendor mode control to tracking on or off
// (camera.Tracker). The camera takes up to a second to switch; this returns
// once the command is accepted, without waiting.
func (opened *device) SetTracking(on bool) error {
	mode := opened.model.Tracking
	if mode == nil {
		return camera.ErrUnsupported
	}
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	unit, current, err := opened.readVendor(mode.GUID, mode.Selector, 2)
	if err != nil {
		return err
	}
	return opened.writeMode(unit, current, on)
}

// ToggleTracking reads the current mode and sets the opposite
// (camera.Tracker). Any mode other than tracking (normal, whiteboard...)
// counts as off, so a press always ends up somewhere predictable.
func (opened *device) ToggleTracking() (bool, error) {
	mode := opened.model.Tracking
	if mode == nil {
		return false, camera.ErrUnsupported
	}
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	unit, current, err := opened.readVendor(mode.GUID, mode.Selector, 2)
	if err != nil {
		return false, err
	}
	if current[0] == mode.Switching {
		return false, camera.ErrBusy
	}
	on := current[0] != mode.On[0]
	return on, opened.writeMode(unit, current, on)
}

// writeMode writes current back with bytes 0-1 set for tracking on or off.
// Callers hold the device's mutex.
func (opened *device) writeMode(unit uint8, current []byte, on bool) error {
	mode := opened.model.Tracking
	encoded := mode.Off
	if on {
		encoded = mode.On
	}
	next := append([]byte(nil), current...)
	next[0], next[1] = encoded[0], encoded[1]
	return opened.control.(uvc.ExtensionWriter).Write(unit, mode.Selector, next)
}

// ToggleGestures reads the camera's gesture bits (camera.GestureController):
// if any gesture is on it switches them all off and remembers which were on;
// if all are off it switches the remembered ones (initially all) back on.
func (opened *device) ToggleGestures() (bool, error) {
	gestures := opened.model.Gestures
	if gestures == nil {
		return false, camera.ErrUnsupported
	}
	opened.mutex.Lock()
	defer opened.mutex.Unlock()
	unit, current, err := opened.readVendor(gestures.GUID, gestures.Selector, 1)
	if err != nil {
		return false, err
	}
	next := append([]byte(nil), current...)
	on := current[0] == 0
	if on {
		next[0] = opened.gestures
		if next[0] == 0 {
			next[0] = gestures.All
		}
	} else {
		opened.gestures = current[0]
		next[0] = 0
	}
	return on, opened.control.(uvc.ExtensionWriter).Write(unit, gestures.Selector, next)
}

// readVendor returns a vendor extension unit control's unit ID and whole
// current value, which must be at least minLength bytes. Callers hold the device's mutex.
func (opened *device) readVendor(guid string, selector uint8, minLength int) (uint8, []byte, error) {
	inspector, lengthKnown := opened.control.(uvc.Inspector)
	_, valueKnown := opened.control.(uvc.ExtensionWriter)
	if !lengthKnown || !valueKnown {
		return 0, nil, fmt.Errorf("%s: vendor controls not available on this platform: %w", opened.model.Name, camera.ErrUnsupported)
	}
	unit, ok := opened.units[guid]
	if !ok {
		advertised, err := inspector.Controls()
		if err != nil {
			return 0, nil, err
		}
		for _, extension := range advertised.Extensions {
			if extension.GUID == guid {
				unit, ok = extension.Unit, true
			}
		}
		if !ok {
			return 0, nil, fmt.Errorf("%s: no extension unit %s: %w", opened.model.Name, guid, camera.ErrUnsupported)
		}
		if opened.units == nil {
			opened.units = map[string]uint8{}
		}
		opened.units[guid] = unit
	}
	length, err := inspector.Read(unit, selector, uvc.GetLen, 2)
	if err != nil || len(length) < 2 {
		return 0, nil, fmt.Errorf("%s: control %d/%d size: %v", opened.model.Name, unit, selector, err)
	}
	size := int(length[0]) | int(length[1])<<8
	if size < minLength {
		return 0, nil, fmt.Errorf("%s: control %d/%d is %d bytes", opened.model.Name, unit, selector, size)
	}
	current, err := inspector.Read(unit, selector, uvc.GetCur, size)
	if err != nil || len(current) != size {
		return 0, nil, fmt.Errorf("%s: reading control %d/%d: %v (%d of %d bytes)", opened.model.Name, unit, selector, err, len(current), size)
	}
	return unit, current, nil
}

func (opened *device) Close() error { return opened.control.Close() }

// Unsupported names the connected USB cameras that are none of the models.
// A failed look names none: the adapters report the same failure.
func Unsupported(backend uvc.Backend, models ...Model) []string {
	nodes, err := backend.Enumerate()
	if err != nil {
		return nil
	}
	supported := New("", backend, models...)
	var names []string
	for _, node := range nodes {
		if _, known := supported.match(node); !known && node.VendorID != 0 {
			names = append(names, node.Name)
		}
	}
	return names
}
