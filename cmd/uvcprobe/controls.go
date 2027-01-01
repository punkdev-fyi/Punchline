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
	size       int
	decode     func([]byte) string
}

func unsigned8(value []byte) string { return fmt.Sprint(value[0]) }

func unsigned16(value []byte) string { return fmt.Sprint(binary.LittleEndian.Uint16(value)) }

func signed16(value []byte) string { return fmt.Sprint(int16(binary.LittleEndian.Uint16(value))) }

func unsigned32(value []byte) string { return fmt.Sprint(binary.LittleEndian.Uint32(value)) }

// panTilt decodes CT_PANTILT_ABSOLUTE: pan and tilt, signed, arc seconds.
func panTilt(value []byte) string {
	pan := int32(binary.LittleEndian.Uint32(value[0:4]))
	tilt := int32(binary.LittleEndian.Uint32(value[4:8]))
	return fmt.Sprintf("pan %.1f° tilt %.1f° (raw %d, %d)", float64(pan)/3600, float64(tilt)/3600, pan, tilt)
}

func privacy(value []byte) string {
	if value[0] == 0 {
		return "0 (open)"
	}
	return fmt.Sprintf("%d (closed)", value[0])
}

// exposureMode decodes CT_AE_MODE: a bitmap (GET_RES lists the supported modes).
func exposureMode(value []byte) string {
	var modes []string
	for bitIndex, name := range []string{"manual", "auto", "shutter priority", "aperture priority"} {
		if value[0]&(1<<bitIndex) != 0 {
			modes = append(modes, name)
		}
	}
	return fmt.Sprintf("0x%02x %v", value[0], modes)
}

func exposure(value []byte) string {
	rawValue := binary.LittleEndian.Uint32(value)
	return fmt.Sprintf("%d (%.1f ms)", rawValue, float64(rawValue)/10)
}

// readables lists the controls worth reading for privacy and gestures.
var readables = []readable{
	{"Privacy", false, 0x11, 1, privacy},
	{"PanTilt (Absolute)", false, 0x0d, 8, panTilt},
	{"Roll (Absolute)", false, 0x0f, 2, signed16},
	{"Zoom (Absolute)", false, 0x0b, 2, unsigned16},
	{"Focus (Absolute)", false, 0x06, 2, unsigned16},
	{"Focus, Auto", false, 0x08, 1, unsigned8},
	{"Auto-Exposure Mode", false, 0x02, 1, exposureMode},
	{"Exposure Time (Absolute)", false, 0x04, 4, exposure},
	{"Brightness", true, 0x02, 2, signed16},
	{"Contrast", true, 0x03, 2, unsigned16},
	{"Gain", true, 0x04, 2, unsigned16},
	{"Backlight Compensation", true, 0x01, 2, unsigned16},
}

// requests per readable; AE mode has no range, only GET_RES (supported modes).
func requestsFor(control readable) []uvc.Request {
	if control.name == "Auto-Exposure Mode" || control.name == "Focus, Auto" || control.name == "Privacy" {
		return []uvc.Request{uvc.GetCur, uvc.GetRes, uvc.GetDef}
	}
	return []uvc.Request{uvc.GetCur, uvc.GetMin, uvc.GetMax, uvc.GetDef}
}

var requestNames = map[uvc.Request]string{uvc.GetCur: "cur", uvc.GetMin: "min", uvc.GetMax: "max", uvc.GetRes: "res", uvc.GetDef: "def"}

// showControls prints everything a camera advertises and reads the
// interesting values. Read-only: it only issues GET requests.
func showControls(backend uvc.Backend, node uvc.Node) {
	fmt.Printf("%s (usb %s)\n", node.Name, node.USBID())
	control, err := backend.Open(node.Path)
	if err != nil {
		fmt.Printf("  open: %v\n", err)
		return
	}
	defer control.Close()
	inspector, ok := control.(uvc.Inspector)
	if !ok {
		fmt.Println("  control listing isn't available on this platform yet (macOS only)")
		return
	}
	advertised, err := inspector.Controls()
	if err != nil {
		fmt.Printf("  %v\n", err)
		return
	}
	fmt.Printf("  camera terminal %d: %s\n", advertised.CameraTerminal, list(advertised.Camera))
	fmt.Printf("  processing unit %d: %s\n", advertised.ProcessingUnit, list(advertised.Processing))
	for _, extension := range advertised.Extensions {
		fmt.Printf("  extension unit %d: GUID %s, %d controls, selectors bitmap 0x%x\n", extension.Unit, extension.GUID, extension.Controls, extension.Bitmap)
	}
	fmt.Println("  values (GET requests only; nothing is changed):")
	for _, known := range readables {
		if !advertised.Has(known.name) {
			continue
		}
		unit := advertised.CameraTerminal
		if known.processing {
			unit = advertised.ProcessingUnit
		}
		var parts []string
		for _, request := range requestsFor(known) {
			value, err := inspector.Read(unit, known.selector, request, known.size)
			switch {
			case err != nil:
				parts = append(parts, requestNames[request]+" error")
			case len(value) < known.size:
				parts = append(parts, fmt.Sprintf("%s short (%d bytes)", requestNames[request], len(value)))
			default:
				parts = append(parts, requestNames[request]+" "+known.decode(value))
			}
		}
		fmt.Printf("    %-26s %s\n", known.name, strings.Join(parts, "; "))
	}
}

func list(listed []string) string {
	if len(listed) == 0 {
		return "(none)"
	}
	return strings.Join(listed, ", ")
}
