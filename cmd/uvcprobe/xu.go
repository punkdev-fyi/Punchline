package main

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/thescottbot/punchline/internal/uvc"
)

// maxXUSelector bounds the selectors tried per extension unit: units
// advertise a selector bitmap, but some (the Link 2 Pro's) set every bit.
const maxXUSelector = 32

// showExtensionUnits prints, for every vendor extension unit selector that
// answers, its size, capabilities and current value. Read-only: GET_LEN,
// GET_INFO and GET_CUR only. Output is stable, so two runs can be diffed
// to see which bytes a feature (tracking, gestures, privacy) changes.
func showExtensionUnits(backend uvc.Backend, node uvc.Node) {
	control, err := backend.Open(node.Path)
	if err != nil {
		fmt.Printf("%s: open: %v\n", node.Name, err)
		return
	}
	defer control.Close()
	inspector, ok := control.(uvc.Inspector)
	if !ok {
		fmt.Printf("%s: extension unit listing isn't available on this platform yet (macOS only)\n", node.Name)
		return
	}
	advertised, err := inspector.Controls()
	if err != nil {
		fmt.Printf("%s: %v\n", node.Name, err)
		return
	}
	fmt.Printf("# %s (usb %s): extension units, GET only\n", node.Name, node.USBID())
	for _, extension := range advertised.Extensions {
		fmt.Printf("unit %d %s\n", extension.Unit, extension.GUID)
		for selector := uint8(1); selector <= maxXUSelector; selector++ {
			length, err := inspector.Read(extension.Unit, selector, uvc.GetLen, 2)
			if err != nil || len(length) < 2 {
				continue // selector not implemented
			}
			size := int(binary.LittleEndian.Uint16(length))
			info := "?"
			if value, err := inspector.Read(extension.Unit, selector, uvc.GetInfo, 1); err == nil && len(value) == 1 {
				info = infoText(value[0])
			}
			current := "(not readable)"
			if size > 0 {
				if value, err := inspector.Read(extension.Unit, selector, uvc.GetCur, size); err == nil {
					current = hexBytes(value)
				} else {
					current = "(error: " + err.Error() + ")"
				}
			}
			fmt.Printf("  sel %2d len %3d %-10s %s\n", selector, size, info, current)
		}
	}
}

// infoText decodes GET_INFO: bit 0 GET supported, bit 1 SET supported,
// bit 2 disabled by automatic mode, bit 3 autoupdate, bit 4 asynchronous.
func infoText(character byte) string {
	var abilities []string
	for bitIndex, name := range []string{"get", "set", "auto-off", "autoupd", "async"} {
		if character&(1<<bitIndex) != 0 {
			abilities = append(abilities, name)
		}
	}
	return "[" + strings.Join(abilities, ",") + "]"
}

func hexBytes(value []byte) string {
	var text strings.Builder
	for i, single := range value {
		if i > 0 {
			text.WriteByte(' ')
		}
		fmt.Fprintf(&text, "%02x", single)
	}
	return text.String()
}
