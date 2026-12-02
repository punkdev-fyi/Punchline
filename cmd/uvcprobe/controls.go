package main

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/thescottbot/punchline/internal/uvc"
)

// readable is a control whose value -controls reads (GET only) and decodes.
type readable struct {
	name       string // as listed in uvc.Controls
	processing bool   // processing unit (else camera terminal)
	selector   uint8
	n          int
	decode     func([]byte) string
}

func u8(b []byte) string { return fmt.Sprint(b[0]) }

func u16(b []byte) string { return fmt.Sprint(binary.LittleEndian.Uint16(b)) }

func s16(b []byte) string { return fmt.Sprint(int16(binary.LittleEndian.Uint16(b))) }

func u32(b []byte) string { return fmt.Sprint(binary.LittleEndian.Uint32(b)) }

// panTilt decodes CT_PANTILT_ABSOLUTE: pan and tilt, signed, arc seconds.
func panTilt(b []byte) string {
	pan := int32(binary.LittleEndian.Uint32(b[0:4]))
	tilt := int32(binary.LittleEndian.Uint32(b[4:8]))
	return fmt.Sprintf("pan %.1f° tilt %.1f° (raw %d, %d)", float64(pan)/3600, float64(tilt)/3600, pan, tilt)
}

func privacy(b []byte) string {
	if b[0] == 0 {
		return "0 (open)"
	}
	return fmt.Sprintf("%d (closed)", b[0])
}

// aeMode decodes CT_AE_MODE: a bitmap (GET_RES lists the supported modes).
func aeMode(b []byte) string {
	var m []string
	for bit, name := range []string{"manual", "auto", "shutter priority", "aperture priority"} {
		if b[0]&(1<<bit) != 0 {
			m = append(m, name)
		}
	}
	return fmt.Sprintf("0x%02x %v", b[0], m)
}

func exposure(b []byte) string {
	v := binary.LittleEndian.Uint32(b)
	return fmt.Sprintf("%d (%.1f ms)", v, float64(v)/10)
}

// readables lists the controls worth reading for privacy and gestures.
var readables = []readable{
	{"Privacy", false, 0x11, 1, privacy},
	{"PanTilt (Absolute)", false, 0x0d, 8, panTilt},
	{"Roll (Absolute)", false, 0x0f, 2, s16},
	{"Zoom (Absolute)", false, 0x0b, 2, u16},
	{"Focus (Absolute)", false, 0x06, 2, u16},
	{"Focus, Auto", false, 0x08, 1, u8},
	{"Auto-Exposure Mode", false, 0x02, 1, aeMode},
	{"Exposure Time (Absolute)", false, 0x04, 4, exposure},
	{"Brightness", true, 0x02, 2, s16},
	{"Contrast", true, 0x03, 2, u16},
	{"Gain", true, 0x04, 2, u16},
	{"Backlight Compensation", true, 0x01, 2, u16},
}

// requests per readable; AE mode has no range, only GET_RES (supported modes).
func requestsFor(r readable) []uvc.Request {
	if r.name == "Auto-Exposure Mode" || r.name == "Focus, Auto" || r.name == "Privacy" {
		return []uvc.Request{uvc.GetCur, uvc.GetRes, uvc.GetDef}
	}
	return []uvc.Request{uvc.GetCur, uvc.GetMin, uvc.GetMax, uvc.GetDef}
}

var requestNames = map[uvc.Request]string{uvc.GetCur: "cur", uvc.GetMin: "min", uvc.GetMax: "max", uvc.GetRes: "res", uvc.GetDef: "def"}

// showControls prints everything a camera advertises and reads the
// interesting values. Read-only: it only issues GET requests.
func showControls(b uvc.Backend, n uvc.Node) {
	fmt.Printf("%s (usb %s)\n", n.Name, n.USBID())
	c, err := b.Open(n.Path)
	if err != nil {
		fmt.Printf("  open: %v\n", err)
		return
	}
	defer c.Close()
	in, ok := c.(uvc.Inspector)
	if !ok {
		fmt.Println("  control listing isn't available on this platform yet (macOS only)")
		return
	}
	cs, err := in.Controls()
	if err != nil {
		fmt.Printf("  %v\n", err)
		return
	}
	fmt.Printf("  camera terminal %d: %s\n", cs.CameraTerminal, list(cs.Camera))
	fmt.Printf("  processing unit %d: %s\n", cs.ProcessingUnit, list(cs.Processing))
	for _, e := range cs.Extensions {
		fmt.Printf("  extension unit %d: GUID %s, %d controls, selectors bitmap 0x%x\n", e.Unit, e.GUID, e.Controls, e.Bitmap)
	}
	fmt.Println("  values (GET requests only; nothing is changed):")
	for _, r := range readables {
		if !cs.Has(r.name) {
			continue
		}
		unit := cs.CameraTerminal
		if r.processing {
			unit = cs.ProcessingUnit
		}
		var parts []string
		for _, req := range requestsFor(r) {
			v, err := in.Read(unit, r.selector, req, r.n)
			switch {
			case err != nil:
				parts = append(parts, requestNames[req]+" error")
			case len(v) < r.n:
				parts = append(parts, fmt.Sprintf("%s short (%d bytes)", requestNames[req], len(v)))
			default:
				parts = append(parts, requestNames[req]+" "+r.decode(v))
			}
		}
		fmt.Printf("    %-26s %s\n", r.name, strings.Join(parts, "; "))
	}
}

func list(s []string) string {
	if len(s) == 0 {
		return "(none)"
	}
	return strings.Join(s, ", ")
}
