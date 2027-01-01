// Package uvc gives direct access to the standard USB Video Class zoom
// control (CT_ZOOM_ABSOLUTE) through each operating system's native camera
// control interface. It is one of only two packages allowed to touch the OS.
package uvc

import (
	"errors"
	"fmt"
	"strings"
)

// Node is a video capture device found by enumeration.
type Node struct {
	// Path opens the device with Backend.Open.
	Path string
	// Name is the OS friendly name.
	Name string
	// VendorID and ProductID are the USB IDs, zero if not a USB device.
	VendorID, ProductID uint16
	// StableID identifies the physical device across reconnects:
	// "vvvv:pppp:SERIAL" when the device reports a serial number, otherwise
	// "vvvv:pppp@<port-specific instance>".
	StableID string
	// PortID is the StableID naming the port, for a device with no serial
	// number; "" for one that has it. StableID leaves the port out while the
	// device is the only one of its kind.
	PortID string
}

// USBID formats the vendor and product IDs as "vvvv:pppp".
func (node Node) USBID() string { return fmt.Sprintf("%04x:%04x", node.VendorID, node.ProductID) }

// Range is the device's raw absolute zoom range.
type Range struct {
	Min, Max, Step, Default int32
}

// Control is an open handle on a device's zoom control.
type Control interface {
	ZoomRange() (Range, error)
	Zoom() (int32, error)
	SetZoom(value int32) error
	Close() error
}

// Backend enumerates and opens devices.
type Backend interface {
	Enumerate() ([]Node, error)
	Open(path string) (Control, error)
}

// VendorControlBackend is implemented by backends that can tell whether their
// controls reach a manufacturer's own controls (Inspector and ExtensionWriter).
// Adapters ask before offering an action that needs one, so that it is never
// offered where it cannot work. A backend without this method reaches none.
type VendorControlBackend interface {
	SupportsVendorControls() bool
}

// Request is a UVC class GET request code.
type Request uint8

const (
	GetCur  Request = 0x81
	GetMin  Request = 0x82
	GetMax  Request = 0x83
	GetRes  Request = 0x84
	GetLen  Request = 0x85 // control size in bytes (2-byte reply)
	GetInfo Request = 0x86 // capabilities (1-byte reply): bit 0 GET, bit 1 SET
	GetDef  Request = 0x87
)

// Inspector is implemented by controls whose backend can describe the
// camera in full (macOS): every control it advertises, and read-only access
// to their values. For diagnostics (uvcprobe -controls).
type Inspector interface {
	Controls() (Controls, error)
	Read(unit, selector uint8, request Request, count int) ([]byte, error)
}

// ExtensionWriter is implemented by controls that can set a vendor
// extension unit control (macOS). Write refuses data whose length differs
// from the control's GET_LEN, since a wrong-sized write can hang some
// firmware.
type ExtensionWriter interface {
	Write(unit, selector uint8, content []byte) error
}

var (
	ErrUnsupportedPlatform = errors.New("uvc: not implemented on this platform")
	ErrNoZoom              = errors.New("uvc: device has no zoom control")
	ErrNotFound            = errors.New("uvc: device not found")
	ErrClosed              = errors.New("uvc: control closed")
)

// portless gives cameras without a USB serial number (such as the Insta360
// Link 2 Pro) an identity that survives moving them to another port. Their
// StableID is "vvvv:pppp@<port>[#iface]"; when no other connected device
// shares that USB ID, the port part is dropped. With two identical
// serial-less cameras the port is kept so they can be told apart.
func portless(nodes []Node) {
	key := func(node Node) (string, bool) {
		head, tail, _ := strings.Cut(node.StableID, "#")
		if !strings.HasPrefix(head, node.USBID()+"@") {
			return "", false
		}
		if tail != "" {
			tail = "#" + tail
		}
		return node.USBID() + tail, true
	}
	count := map[string]int{}
	for _, node := range nodes {
		if identity, ok := key(node); ok {
			count[identity]++
		}
	}
	for i, node := range nodes {
		identity, ok := key(node)
		if !ok {
			continue
		}
		nodes[i].PortID = node.StableID
		if count[identity] == 1 {
			nodes[i].StableID = identity
		}
	}
}

// SettleIdentities gives freshly enumerated nodes their final identities. Every
// backend does this, the one for tests included.
func SettleIdentities(nodes []Node) { portless(nodes) }

// parseUSBIDs extracts vid_xxxx and pid_xxxx from a device path or instance
// ID, case-insensitively.
func parseUSBIDs(identity string) (vendor, product uint16, ok bool) {
	lower := strings.ToLower(identity)
	vendorStart := strings.Index(lower, "vid_")
	productStart := strings.Index(lower, "pid_")
	if vendorStart < 0 || productStart < 0 || len(lower) < vendorStart+8 || len(lower) < productStart+8 {
		return 0, 0, false
	}
	var vendorNumber, productNumber uint16
	if _, err := fmt.Sscanf(lower[vendorStart+4:vendorStart+8], "%04x", &vendorNumber); err != nil {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(lower[productStart+4:productStart+8], "%04x", &productNumber); err != nil {
		return 0, 0, false
	}
	return vendorNumber, productNumber, true
}
