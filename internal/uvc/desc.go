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

// videoFunction is one Video Control interface found in a configuration
// descriptor.
type videoFunction struct {
	Interface  uint8 // bInterfaceNumber of the Video Control interface
	HasCamera  bool  // a camera input terminal was found
	TerminalID uint8 // its bTerminalID
	Zoom       bool  // the camera terminal advertises absolute zoom
}

// parseVideoControl lists the Video Control interfaces in a full
// configuration descriptor (as returned by GET_DESCRIPTOR(CONFIGURATION)),
// with each one's first camera terminal. Malformed trailing data is ignored.
func parseVideoControl(descriptor []byte) []videoFunction {
	var functions []videoFunction
	inVideoControl := false
	for i := 0; i+2 <= len(descriptor); {
		length := int(descriptor[i])
		if length < 2 || i+length > len(descriptor) {
			break
		}
		section := descriptor[i : i+length]
		i += length
		switch section[1] {
		case usbDescInterface:
			if length < 9 {
				inVideoControl = false
				continue
			}
			// Only alternate setting 0 carries the class-specific VC header.
			inVideoControl = section[5] == usbClassVideo && section[6] == usbSubclassVC && section[3] == 0
			if inVideoControl {
				functions = append(functions, videoFunction{Interface: section[2]})
			}
		case csInterface:
			if !inVideoControl || length < 8 || section[2] != vcInputTerminal {
				continue
			}
			if uint16(section[4])|uint16(section[5])<<8 != ittCamera {
				continue
			}
			function := &functions[len(functions)-1]
			if function.HasCamera {
				continue
			}
			function.HasCamera, function.TerminalID = true, section[3]
			if length >= 15 {
				end := 15 + int(section[14])
				if end > length {
					end = length
				}
				controlBits := section[15:end]
				byteIndex, bitIndex := ctZoomAbsoluteBit/8, ctZoomAbsoluteBit%8
				function.Zoom = len(controlBits) > byteIndex && controlBits[byteIndex]&(1<<bitIndex) != 0
			}
		}
	}
	return functions
}

// full control listing (diagnostics)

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
func (controls Controls) Has(name string) bool {
	for _, candidate := range controls.Camera {
		if candidate == name {
			return true
		}
	}
	for _, candidate := range controls.Processing {
		if candidate == name {
			return true
		}
	}
	return false
}

func bitmap(content []byte) uint64 {
	var value uint64
	for i := 0; i < len(content) && i < 8; i++ {
		value |= uint64(content[i]) << (8 * i)
	}
	return value
}

func names(bits uint64, table []string) []string {
	var listed []string
	for i := 0; i < 64; i++ {
		if bits&(1<<i) == 0 {
			continue
		}
		if i < len(table) && table[i] != "" {
			listed = append(listed, table[i])
		} else {
			listed = append(listed, fmt.Sprintf("reserved bit %d", i))
		}
	}
	return listed
}

// formatGUID formats a USB GUID (first three fields little-endian).
func formatGUID(content []byte) string {
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		content[3], content[2], content[1], content[0], content[5], content[4], content[7], content[6], content[8], content[9], content[10], content[11], content[12], content[13], content[14], content[15])
}

// parseControls lists every control each Video Control interface in a
// configuration descriptor advertises. Malformed data is skipped.
func parseControls(descriptor []byte) []Controls {
	var interfaces []Controls
	inVideoControl := false
	for i := 0; i+2 <= len(descriptor); {
		length := int(descriptor[i])
		if length < 2 || i+length > len(descriptor) {
			break
		}
		section := descriptor[i : i+length]
		i += length
		if section[1] == usbDescInterface {
			inVideoControl = length >= 9 && section[5] == usbClassVideo && section[6] == usbSubclassVC && section[3] == 0
			if inVideoControl {
				interfaces = append(interfaces, Controls{Interface: section[2]})
			}
			continue
		}
		if !inVideoControl || section[1] != csInterface || length < 4 {
			continue
		}
		advertised := &interfaces[len(interfaces)-1]
		switch section[2] {
		case vcInputTerminal:
			if length >= 15 && uint16(section[4])|uint16(section[5])<<8 == ittCamera && advertised.CameraTerminal == 0 {
				advertised.CameraTerminal = section[3]
				end := min(15+int(section[14]), length)
				advertised.Camera = names(bitmap(section[15:end]), cameraControlNames)
			}
		case vcProcessingUnit:
			if length >= 8 && advertised.ProcessingUnit == 0 {
				advertised.ProcessingUnit = section[3]
				end := min(8+int(section[7]), length)
				advertised.Processing = names(bitmap(section[8:end]), processingControlNames)
			}
		case vcExtensionUnit:
			if length < 22 {
				continue
			}
			inputPins := int(section[21])
			extension := Extension{Unit: section[3], GUID: formatGUID(section[4:20]), Controls: int(section[20])}
			if sizeOffset := 22 + inputPins; sizeOffset < length {
				end := min(sizeOffset+1+int(section[sizeOffset]), length)
				extension.Bitmap = bitmap(section[sizeOffset+1 : end])
			}
			advertised.Extensions = append(advertised.Extensions, extension)
		}
	}
	return interfaces
}
