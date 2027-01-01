// Package insta360 supports the Insta360 Link 2 Pro through standard UVC.
//
// The Link SDK's zoom calls (GetZoomAbsoluteRange / SetZoomAbsolute) are the
// standard UVC CT_ZOOM_ABSOLUTE control, which the camera exposes directly,
// so neither the SDK nor Insta360 Link Controller is needed.
package insta360

import (
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/uvcadapter"
	"github.com/thescottbot/punchline/internal/uvc"
)

// Link2Pro is the Insta360 Link 2 Pro (USB 2e1a:4c06). Probed on macOS: UVC
// zoom 100..400, step 1, default 100; every value in the range is accepted
// and read back, and a command completes in under 1 ms. A visual sweep
// confirmed a smooth zoom with 400 = 4x. The camera reports
// no USB serial number, so its ID is port-independent only while it is the
// only Link 2 Pro connected (see uvc.Node.StableID). Its 4x close-up is too
// much for some shots, so it also offers a 2x halfway level. It can also
// switch its AI tracking and its hand gestures on and off through vendor
// controls.
var Link2Pro = uvcadapter.Model{
	Name:                 "Insta360 Link 2 Pro",
	VendorID:             0x2e1a,
	ProductID:            0x4c06,
	MaxMagnification:     4,
	HalfwayMagnification: 2,
	// AI tracking: byte 0 of the mode control (normal 0, tracking 1).
	// Found by community reverse-engineering, then confirmed on this camera
	// (firmware v0.2.9.8): the touch circle turns blue / green and tracking
	// starts / stops. The control is 61 bytes on this firmware (52 on
	// older ones), hence read-modify-write. See docs/CONTROLS.md.
	Tracking: &uvcadapter.VendorMode{
		GUID:      "faf1672d-b71b-4793-8c91-7b1c9b7f95f8",
		Selector:  2,
		On:        [2]byte{0x01, 0x00},
		Off:       [2]byte{0x00, 0x00},
		Switching: 0xff, // read for ~1 s after a change (observed)
	},
	// Hand gestures: a bitmask, found by switching each gesture off in Link
	// Controller between read-only snapshots (docs/CONTROLS.md): bit 1
	// palm (AI tracking), bit 2 L (zoom), bit 3 V (whiteboard).
	Gestures: &uvcadapter.VendorBitmask{
		GUID:     "faf1672d-b71b-4793-8c91-7b1c9b7f95f8",
		Selector: 5,
		All:      0x0e,
	},
}

// New returns the Insta360 adapter.
func New(backend uvc.Backend) camera.Adapter { return uvcadapter.New("insta360", backend, Link2Pro) }
