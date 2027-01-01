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
func (a *Adapter) capability(m Model) camera.ZoomCapability {
	vendorControls := false
	if backend, ok := a.backend.(uvc.VendorControlBackend); ok {
		vendorControls = backend.SupportsVendorControls()
	}
	return camera.ZoomCapability{
		MaxMagnification:     m.MaxMagnification,
		HalfwayMagnification: m.HalfwayMagnification,
		Tracking:             vendorControls && m.Tracking != nil,
		Gestures:             vendorControls && m.Gestures != nil,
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

func (a *Adapter) Name() string { return a.name }

func (a *Adapter) match(n uvc.Node) (Model, bool) {
	for _, m := range a.models {
		if n.VendorID == m.VendorID && n.ProductID == m.ProductID {
			return m, true
		}
	}
	return Model{}, false
}

func (a *Adapter) id(n uvc.Node) camera.DeviceID {
	return camera.DeviceID(a.name + ":" + n.StableID)
}

type found struct {
	node  uvc.Node
	model Model
	info  camera.DeviceInfo
}

func (a *Adapter) scan() ([]found, error) {
	nodes, err := a.backend.Enumerate()
	if err != nil {
		return nil, err
	}
	var out []found
	count := map[string]int{}
	for _, n := range nodes {
		m, ok := a.match(n)
		if !ok {
			continue
		}
		count[m.Name]++
		name := m.Name
		if count[m.Name] > 1 {
			name = fmt.Sprintf("%s (%d)", m.Name, count[m.Name])
		}
		info := camera.DeviceInfo{ID: a.id(n), Name: name, Model: m.Name, Adapter: a.name, Zoom: a.capability(m), Attachment: n.Path}
		if n.PortID != "" {
			info.PortID = camera.DeviceID(a.name + ":" + n.PortID)
		}
		out = append(out, found{n, m, info})
	}
	return out, nil
}

func (a *Adapter) Discover() ([]camera.DeviceInfo, error) {
	fs, err := a.scan()
	if err != nil {
		return nil, err
	}
	out := make([]camera.DeviceInfo, len(fs))
	for i, f := range fs {
		out[i] = f.info
	}
	return out, nil
}

func (a *Adapter) Open(id camera.DeviceID) (camera.Device, error) {
	fs, err := a.scan()
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		if f.info.ID != id {
			continue
		}
		m, info := f.model, f.info
		c, err := a.backend.Open(f.node.Path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", m.Name, err)
		}
		ur, err := c.ZoomRange()
		r := zoom.Range(ur)
		if err != nil || !r.Valid() {
			c.Close()
			return nil, fmt.Errorf("%s: %w (range %+v, %v)", m.Name, camera.ErrZoomUnsupported, ur, err)
		}
		return &device{info: info, model: m, ctl: c, r: r}, nil
	}
	return nil, fmt.Errorf("%s: %w", id, camera.ErrNotFound)
}

type device struct {
	mu       sync.Mutex
	info     camera.DeviceInfo
	model    Model
	ctl      uvc.Control
	r        zoom.Range
	units    map[string]uint8 // vendor extension units by GUID, found on first use
	gestures byte             // gesture bits to restore when switching gestures on
}

func (d *device) Info() camera.DeviceInfo { return d.info }

func (d *device) Capability() camera.ZoomCapability {
	c := d.info.Zoom // the same answer as at discovery
	c.Description = fmt.Sprintf("UVC zoom raw %d..%d step %d default %d = 1x..%gx",
		d.r.Min, d.r.Max, d.r.Step, d.r.Default, d.model.MaxMagnification)
	if c.HalfwayMagnification > 0 {
		c.Description += fmt.Sprintf(", halfway %gx", c.HalfwayMagnification)
	}
	return c
}

func (d *device) SetMagnification(mag float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ctl.SetZoom(zoom.ToRaw(mag, d.model.MaxMagnification, d.r))
}

func (d *device) Magnification() (float64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, err := d.ctl.Zoom()
	if err != nil {
		return 0, err
	}
	return zoom.FromRaw(v, d.model.MaxMagnification, d.r), nil
}

// SetTracking sets the model's vendor mode control to tracking on or off
// (camera.Tracker). The camera takes up to a second to switch; this returns
// once the command is accepted, without waiting.
func (d *device) SetTracking(on bool) error {
	vm := d.model.Tracking
	if vm == nil {
		return camera.ErrUnsupported
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	unit, cur, err := d.readVendor(vm.GUID, vm.Selector, 2)
	if err != nil {
		return err
	}
	return d.writeMode(unit, cur, on)
}

// ToggleTracking reads the current mode and sets the opposite
// (camera.Tracker). Any mode other than tracking (normal, whiteboard...)
// counts as off, so a press always ends up somewhere predictable.
func (d *device) ToggleTracking() (bool, error) {
	vm := d.model.Tracking
	if vm == nil {
		return false, camera.ErrUnsupported
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	unit, cur, err := d.readVendor(vm.GUID, vm.Selector, 2)
	if err != nil {
		return false, err
	}
	if cur[0] == vm.Switching {
		return false, camera.ErrBusy
	}
	on := cur[0] != vm.On[0]
	return on, d.writeMode(unit, cur, on)
}

// writeMode writes cur back with bytes 0-1 set for tracking on or off.
// Callers hold d.mu.
func (d *device) writeMode(unit uint8, cur []byte, on bool) error {
	vm := d.model.Tracking
	b := vm.Off
	if on {
		b = vm.On
	}
	next := append([]byte(nil), cur...)
	next[0], next[1] = b[0], b[1]
	return d.ctl.(uvc.ExtensionWriter).Write(unit, vm.Selector, next)
}

// ToggleGestures reads the camera's gesture bits (camera.GestureController):
// if any gesture is on it switches them all off and remembers which were on;
// if all are off it switches the remembered ones (initially all) back on.
func (d *device) ToggleGestures() (bool, error) {
	gm := d.model.Gestures
	if gm == nil {
		return false, camera.ErrUnsupported
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	unit, cur, err := d.readVendor(gm.GUID, gm.Selector, 1)
	if err != nil {
		return false, err
	}
	next := append([]byte(nil), cur...)
	on := cur[0] == 0
	if on {
		next[0] = d.gestures
		if next[0] == 0 {
			next[0] = gm.All
		}
	} else {
		d.gestures = cur[0]
		next[0] = 0
	}
	return on, d.ctl.(uvc.ExtensionWriter).Write(unit, gm.Selector, next)
}

// readVendor returns a vendor extension unit control's unit ID and whole
// current value, which must be at least minLen bytes. Callers hold d.mu.
func (d *device) readVendor(guid string, sel uint8, minLen int) (uint8, []byte, error) {
	in, ok1 := d.ctl.(uvc.Inspector)
	_, ok2 := d.ctl.(uvc.ExtensionWriter)
	if !ok1 || !ok2 {
		return 0, nil, fmt.Errorf("%s: vendor controls not available on this platform: %w", d.model.Name, camera.ErrUnsupported)
	}
	unit, ok := d.units[guid]
	if !ok {
		cs, err := in.Controls()
		if err != nil {
			return 0, nil, err
		}
		for _, e := range cs.Extensions {
			if e.GUID == guid {
				unit, ok = e.Unit, true
			}
		}
		if !ok {
			return 0, nil, fmt.Errorf("%s: no extension unit %s: %w", d.model.Name, guid, camera.ErrUnsupported)
		}
		if d.units == nil {
			d.units = map[string]uint8{}
		}
		d.units[guid] = unit
	}
	l, err := in.Read(unit, sel, uvc.GetLen, 2)
	if err != nil || len(l) < 2 {
		return 0, nil, fmt.Errorf("%s: control %d/%d size: %v", d.model.Name, unit, sel, err)
	}
	size := int(l[0]) | int(l[1])<<8
	if size < minLen {
		return 0, nil, fmt.Errorf("%s: control %d/%d is %d bytes", d.model.Name, unit, sel, size)
	}
	cur, err := in.Read(unit, sel, uvc.GetCur, size)
	if err != nil || len(cur) != size {
		return 0, nil, fmt.Errorf("%s: reading control %d/%d: %v (%d of %d bytes)", d.model.Name, unit, sel, err, len(cur), size)
	}
	return unit, cur, nil
}

func (d *device) Close() error { return d.ctl.Close() }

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
