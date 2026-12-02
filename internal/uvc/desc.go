package uvc

// USB Video Class descriptor parsing and request constants, shared by
// backends that talk to the device directly (macOS). Pure Go and
// platform-independent so it can be unit tested anywhere.

import "fmt"

const (
	usbDescInterface   = 0x04
	usbClassVideo      = 0x0e
	usbSubclassVC      = 0x01
	csInterface        = 0x24
	vcInputTerminal    = 0x02
	ittCamera          = 0x0201
	ctZoomAbsolute     = 0x0b // CT_ZOOM_ABSOLUTE_CONTROL selector
	ctZoomAbsoluteBit  = 9    // bit in the camera terminal's bmControls
	uvcSetCur          = 0x01
	uvcGetCur          = 0x81
	uvcGetMin          = 0x82
	uvcGetMax          = 0x83
	uvcGetRes          = 0x84
	uvcGetDef          = 0x87
	reqTypeClassIfOut  = 0x21 // host-to-device, class, interface
	reqTypeClassIfIn   = 0xa1 // device-to-host, class, interface
	zoomAbsoluteLength = 2    // wObjectiveFocalLength, unsigned 16-bit
)

// vcFunction is one Video Control interface found in a configuration
// descriptor.
type vcFunction struct {
	Interface  uint8 // bInterfaceNumber of the Video Control interface
	HasCamera  bool  // a camera input terminal was found
	TerminalID uint8 // its bTerminalID
	Zoom       bool  // the camera terminal advertises absolute zoom
}

// parseVideoControl lists the Video Control interfaces in a full
// configuration descriptor (as returned by GET_DESCRIPTOR(CONFIGURATION)),
// with each one's first camera terminal. Malformed trailing data is ignored.
func parseVideoControl(cfg []byte) []vcFunction {
	var out []vcFunction
	inVC := false
	for i := 0; i+2 <= len(cfg); {
		l := int(cfg[i])
		if l < 2 || i+l > len(cfg) {
			break
		}
		d := cfg[i : i+l]
		i += l
		switch d[1] {
		case usbDescInterface:
			if l < 9 {
				inVC = false
				continue
			}
			// Only alternate setting 0 carries the class-specific VC header.
			inVC = d[5] == usbClassVideo && d[6] == usbSubclassVC && d[3] == 0
			if inVC {
				out = append(out, vcFunction{Interface: d[2]})
			}
		case csInterface:
			if !inVC || l < 8 || d[2] != vcInputTerminal {
				continue
			}
			if uint16(d[4])|uint16(d[5])<<8 != ittCamera {
				continue
			}
			f := &out[len(out)-1]
			if f.HasCamera {
				continue
			}
			f.HasCamera, f.TerminalID = true, d[3]
			if l >= 15 {
				end := 15 + int(d[14])
				if end > l {
					end = l
				}
				ctrls := d[15:end]
				byteIdx, bit := ctZoomAbsoluteBit/8, ctZoomAbsoluteBit%8
				f.Zoom = len(ctrls) > byteIdx && ctrls[byteIdx]&(1<<bit) != 0
			}
		}
	}
	return out
}

// ---- full control listing (diagnostics) ----------------------------------

const (
	vcProcessingUnit = 0x05
	vcExtensionUnit  = 0x06
)

// Camera terminal controls by bmControls bit (UVC 1.5, table 3-6).
var cameraControlNames = []string{
	"Scanning Mode", "Auto-Exposure Mode", "Auto-Exposure Priority", "Exposure Time (Absolute)",
	"Exposure Time (Relative)", "Focus (Absolute)", "Focus (Relative)", "Iris (Absolute)",
	"Iris (Relative)", "Zoom (Absolute)", "Zoom (Relative)", "PanTilt (Absolute)",
	"PanTilt (Relative)", "Roll (Absolute)", "Roll (Relative)", "", "", "Focus, Auto",
	"Privacy", "Focus, Simple", "Window", "Region of Interest",
}

// Processing unit controls by bmControls bit (UVC 1.5, table 3-8).
var processingControlNames = []string{
	"Brightness", "Contrast", "Hue", "Saturation", "Sharpness", "Gamma",
	"White Balance Temperature", "White Balance Component", "Backlight Compensation", "Gain",
	"Power Line Frequency", "Hue, Auto", "White Balance Temperature, Auto",
	"White Balance Component, Auto", "Digital Multiplier", "Digital Multiplier Limit",
	"Analog Video Standard", "Analog Lock Status", "Contrast, Auto",
}

// Controls is everything one Video Control interface advertises.
type Controls struct {
	Interface      uint8
	CameraTerminal uint8 // 0: none
	Camera         []string
	ProcessingUnit uint8 // 0: none
	Processing     []string
	Extensions     []Extension
}

// Extension is a vendor extension unit: its controls are defined by the
// vendor, identified by GUID.
type Extension struct {
	Unit     uint8
	GUID     string
	Controls int    // bNumControls
	Bitmap   uint64 // which selectors (bit n = selector n+1) are present
}

// Has reports whether the named control is advertised by the camera
// terminal or processing unit.
func (c Controls) Has(name string) bool {
	for _, n := range c.Camera {
		if n == name {
			return true
		}
	}
	for _, n := range c.Processing {
		if n == name {
			return true
		}
	}
	return false
}

func bitmap(b []byte) uint64 {
	var v uint64
	for i := 0; i < len(b) && i < 8; i++ {
		v |= uint64(b[i]) << (8 * i)
	}
	return v
}

func names(bits uint64, table []string) []string {
	var out []string
	for i := 0; i < 64; i++ {
		if bits&(1<<i) == 0 {
			continue
		}
		if i < len(table) && table[i] != "" {
			out = append(out, table[i])
		} else {
			out = append(out, fmt.Sprintf("reserved bit %d", i))
		}
	}
	return out
}

// guid formats a USB GUID (first three fields little-endian).
func guid(b []byte) string {
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[3], b[2], b[1], b[0], b[5], b[4], b[7], b[6], b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15])
}

// parseControls lists every control each Video Control interface in a
// configuration descriptor advertises. Malformed data is skipped.
func parseControls(cfg []byte) []Controls {
	var out []Controls
	inVC := false
	for i := 0; i+2 <= len(cfg); {
		l := int(cfg[i])
		if l < 2 || i+l > len(cfg) {
			break
		}
		d := cfg[i : i+l]
		i += l
		if d[1] == usbDescInterface {
			inVC = l >= 9 && d[5] == usbClassVideo && d[6] == usbSubclassVC && d[3] == 0
			if inVC {
				out = append(out, Controls{Interface: d[2]})
			}
			continue
		}
		if !inVC || d[1] != csInterface || l < 4 {
			continue
		}
		c := &out[len(out)-1]
		switch d[2] {
		case vcInputTerminal:
			if l >= 15 && uint16(d[4])|uint16(d[5])<<8 == ittCamera && c.CameraTerminal == 0 {
				c.CameraTerminal = d[3]
				end := min(15+int(d[14]), l)
				c.Camera = names(bitmap(d[15:end]), cameraControlNames)
			}
		case vcProcessingUnit:
			if l >= 8 && c.ProcessingUnit == 0 {
				c.ProcessingUnit = d[3]
				end := min(8+int(d[7]), l)
				c.Processing = names(bitmap(d[8:end]), processingControlNames)
			}
		case vcExtensionUnit:
			if l < 22 {
				continue
			}
			p := int(d[21])
			e := Extension{Unit: d[3], GUID: guid(d[4:20]), Controls: int(d[20])}
			if cs := 22 + p; cs < l {
				end := min(cs+1+int(d[cs]), l)
				e.Bitmap = bitmap(d[cs+1 : end])
			}
			c.Extensions = append(c.Extensions, e)
		}
	}
	return out
}
