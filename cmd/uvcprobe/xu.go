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
func showExtensionUnits(b uvc.Backend, n uvc.Node) {
	c, err := b.Open(n.Path)
	if err != nil {
		fmt.Printf("%s: open: %v\n", n.Name, err)
		return
	}
	defer c.Close()
	in, ok := c.(uvc.Inspector)
	if !ok {
		fmt.Printf("%s: extension unit listing isn't available on this platform yet (macOS only)\n", n.Name)
		return
	}
	cs, err := in.Controls()
	if err != nil {
		fmt.Printf("%s: %v\n", n.Name, err)
		return
	}
	fmt.Printf("# %s (usb %s): extension units, GET only\n", n.Name, n.USBID())
	for _, e := range cs.Extensions {
		fmt.Printf("unit %d %s\n", e.Unit, e.GUID)
		for sel := uint8(1); sel <= maxXUSelector; sel++ {
			l, err := in.Read(e.Unit, sel, uvc.GetLen, 2)
			if err != nil || len(l) < 2 {
				continue // selector not implemented
			}
			size := int(binary.LittleEndian.Uint16(l))
			info := "?"
			if v, err := in.Read(e.Unit, sel, uvc.GetInfo, 1); err == nil && len(v) == 1 {
				info = infoText(v[0])
			}
			cur := "(not readable)"
			if size > 0 {
				if v, err := in.Read(e.Unit, sel, uvc.GetCur, size); err == nil {
					cur = hexBytes(v)
				} else {
					cur = "(error: " + err.Error() + ")"
				}
			}
			fmt.Printf("  sel %2d len %3d %-10s %s\n", sel, size, info, cur)
		}
	}
}

// infoText decodes GET_INFO: bit 0 GET supported, bit 1 SET supported,
// bit 2 disabled by automatic mode, bit 3 autoupdate, bit 4 asynchronous.
func infoText(b byte) string {
	var f []string
	for bit, name := range []string{"get", "set", "auto-off", "autoupd", "async"} {
		if b&(1<<bit) != 0 {
			f = append(f, name)
		}
	}
	return "[" + strings.Join(f, ",") + "]"
}

func hexBytes(v []byte) string {
	var sb strings.Builder
	for i, x := range v {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02x", x)
	}
	return sb.String()
}
