// Package camera defines the interface every webcam adapter implements.
// The application core depends only on these types: never on SDK types or
// raw device zoom values.
package camera

import (
	"errors"
	"strings"
)

// DeviceID identifies a physical camera stably across reconnects where the
// hardware allows (for USB, vendor:product:serial).
type DeviceID string

// WithoutPort is the ID the same camera has while it is the only one of its kind.
func (id DeviceID) WithoutPort() DeviceID {
	withoutPort, rest, named := strings.Cut(string(id), "@")
	if !named {
		return id
	}
	if _, cameraInterface, several := strings.Cut(rest, "#"); several {
		withoutPort += "#" + cameraInterface
	}
	return DeviceID(withoutPort)
}

// DeviceInfo describes a discovered, supported camera.
type DeviceInfo struct {
	ID      DeviceID
	Name    string // friendly name for menus
	Model   string // e.g. "Logitech StreamCam"
	Adapter string // name of the adapter that found it
	// PortID is the ID naming the port, for a camera with no serial number; ""
	// for one that has it. ID leaves the port out while the camera is the only
	// one of its kind.
	PortID DeviceID
	// Attachment changes when the camera is plugged in again, where the system
	// tells. It marks one physical camera while its ID may change.
	Attachment string
	// Zoom is the model's zoom capability, known at discovery so the menu
	// can show a camera's levels while it is disconnected. Description may
	// be empty until the device is opened.
	Zoom ZoomCapability
}

// ZoomCapability describes a device's zoom in logical terms.
type ZoomCapability struct {
	// MaxMagnification is the largest supported magnification (1 = none).
	MaxMagnification float64
	// HalfwayMagnification is the model's intermediate level, or 0 when the
	// model has none (then the halfway hotkey is not offered).
	HalfwayMagnification float64
	// Tracking reports that the device can switch its AI tracking on and
	// off (it implements Tracker); the tracking hotkey is offered only then.
	Tracking bool
	// Gestures reports that the device's hand gestures can be switched on
	// and off (it implements GestureController).
	Gestures bool
	// Description is free text for diagnostics, e.g. the raw range.
	Description string
}

// Device is an open camera.
//
// Implementations must be safe for use from one goroutine at a time; the
// core serialises calls per device.
type Device interface {
	Info() DeviceInfo
	Capability() ZoomCapability
	// SetMagnification issues an absolute zoom command. The magnification is clamped to
	// [1, MaxMagnification].
	SetMagnification(magnification float64) error
	// Magnification reads the current zoom, or ErrUnsupported.
	Magnification() (float64, error)
	// Close releases the device. It is safe to call more than once.
	Close() error
}

// Tracker is implemented by devices with an AI tracking mode.
type Tracker interface {
	// SetTracking switches AI tracking on or off.
	SetTracking(on bool) error
	// ToggleTracking reads the camera's current mode and switches tracking
	// to the opposite, so it stays right even when the camera changed mode
	// by itself. It returns the new state, or ErrBusy while the camera is
	// still switching from an earlier command.
	ToggleTracking() (on bool, err error)
}

// GestureController is implemented by devices with hand gesture control.
type GestureController interface {
	// ToggleGestures switches gestures off if any are on (remembering
	// which), or back on if all are off. It returns the new state.
	ToggleGestures() (on bool, err error)
}

// Adapter discovers and opens one family of cameras.
type Adapter interface {
	Name() string
	// Discover lists currently connected supported cameras.
	Discover() ([]DeviceInfo, error)
	// Open connects to a camera returned by Discover.
	Open(id DeviceID) (Device, error)
}

var (
	ErrNotFound        = errors.New("camera not found")
	ErrUnsupported     = errors.New("operation not supported by camera")
	ErrZoomUnsupported = errors.New("camera does not expose a zoom control")
	ErrClosed          = errors.New("camera closed")
	ErrBusy            = errors.New("camera is busy switching modes")
)
