package main

import (
	"fmt"
	"time"

	"github.com/thescottbot/punchline/internal/camera/insta360"
	"github.com/thescottbot/punchline/internal/uvc"
)

// Insta360 Link vendor controls. The mode control's location and values
// come from the app's camera model (one source of truth); the flag control
// is reported for diagnostics only. See docs/CONTROLS.md.
var (
	instaModeGUID      = insta360.Link2Pro.Tracking.GUID
	instaModeSelector  = insta360.Link2Pro.Tracking.Selector
	instaModeNormal    = insta360.Link2Pro.Tracking.Off[0]
	instaModeTracking  = insta360.Link2Pro.Tracking.On[0]
	instaModeSwitching = insta360.Link2Pro.Tracking.Switching
)

const (
	instaFlagGUID     = "a8bd5df2-1a98-474e-8dd0-d92672d194fa" // unit 11
	instaFlagSelector = 2                                      // follows tracking (observed)
)

// knownModes are the mode byte values reported for this control.
var knownModes = map[byte]string{0: "normal", 1: "AI tracking", 4: "whiteboard", 5: "overhead", 6: "desk view", 7: "auto framing", 8: "smart whiteboard", 0x0a: "smart whiteboard"}

func unitFor(advertised uvc.Controls, guid string) (uint8, bool) {
	for _, extension := range advertised.Extensions {
		if extension.GUID == guid {
			return extension.Unit, true
		}
	}
	return 0, false
}

// setTracking sets the Insta360 mode to AI tracking (on) or normal (off) by
// read-modify-write of the mode control, then reads it back. It writes one
// control, at exactly its GET_LEN, changing only bytes 0 and 1.
func setTracking(backend uvc.Backend, node uvc.Node, on bool) error {
	control, err := backend.Open(node.Path)
	if err != nil {
		return err
	}
	defer control.Close()
	inspector, lengthKnown := control.(uvc.Inspector)
	writer, valueKnown := control.(uvc.ExtensionWriter)
	if !lengthKnown || !valueKnown {
		return fmt.Errorf("vendor controls aren't available on this platform yet (macOS only)")
	}
	advertised, err := inspector.Controls()
	if err != nil {
		return err
	}
	unit, ok := unitFor(advertised, instaModeGUID)
	if !ok {
		return fmt.Errorf("%s has no Insta360 mode unit (GUID %s)", node.Name, instaModeGUID)
	}
	flagUnit, hasFlag := unitFor(advertised, instaFlagGUID)

	length, err := inspector.Read(unit, instaModeSelector, uvc.GetLen, 2)
	if err != nil || len(length) < 2 {
		return fmt.Errorf("GET_LEN: %v", err)
	}
	size := int(length[0]) | int(length[1])<<8
	if size < 2 {
		return fmt.Errorf("mode control is only %d bytes", size)
	}
	current, err := inspector.Read(unit, instaModeSelector, uvc.GetCur, size)
	if err != nil || len(current) != size {
		return fmt.Errorf("GET_CUR: %v (%d of %d bytes)", err, len(current), size)
	}
	name, known := knownModes[current[0]]
	if !known {
		return fmt.Errorf("current mode byte 0x%02x is not a known mode; not writing", current[0])
	}
	report := func(label string, value []byte) {
		flagText := "?"
		if hasFlag {
			if flags, err := inspector.Read(flagUnit, instaFlagSelector, uvc.GetCur, 1); err == nil && len(flags) == 1 {
				flagText = fmt.Sprintf("%02x", flags[0])
			}
		}
		fmt.Printf("%-7s mode byte 0x%02x (%s), flag byte 0x%02x; unit %d/%d = %s\n", label, value[0], knownModes[value[0]], value[1], flagUnit, instaFlagSelector, flagText)
	}
	report("before", current)

	want := instaModeNormal
	if on {
		want = instaModeTracking
	}
	if current[0] == want && current[1] == 0 {
		fmt.Printf("already %s; nothing written\n", name)
		return nil
	}
	next := append([]byte(nil), current...)
	next[0], next[1] = want, 0x00
	if err := writer.Write(unit, instaModeSelector, next); err != nil {
		return err
	}
	// The camera reads 0xff while it switches modes (seen on the Link 2
	// Pro, about a second); wait for it to settle.
	var after []byte
	start := time.Now()
	for {
		after, err = inspector.Read(unit, instaModeSelector, uvc.GetCur, size)
		if err != nil || len(after) != size {
			return fmt.Errorf("read back: %v", err)
		}
		if after[0] != instaModeSwitching || time.Since(start) > 5*time.Second {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	report("after", after)
	fmt.Printf("settled in %v\n", time.Since(start).Round(10*time.Millisecond))
	if after[0] != want {
		return fmt.Errorf("camera did not take the mode (reads 0x%02x)", after[0])
	}
	return nil
}
