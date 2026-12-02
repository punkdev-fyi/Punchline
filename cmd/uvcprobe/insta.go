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

func unitFor(cs uvc.Controls, guid string) (uint8, bool) {
	for _, e := range cs.Extensions {
		if e.GUID == guid {
			return e.Unit, true
		}
	}
	return 0, false
}

// setTracking sets the Insta360 mode to AI tracking (on) or normal (off) by
// read-modify-write of the mode control, then reads it back. It writes one
// control, at exactly its GET_LEN, changing only bytes 0 and 1.
func setTracking(b uvc.Backend, n uvc.Node, on bool) error {
	c, err := b.Open(n.Path)
	if err != nil {
		return err
	}
	defer c.Close()
	in, ok1 := c.(uvc.Inspector)
	w, ok2 := c.(uvc.ExtensionWriter)
	if !ok1 || !ok2 {
		return fmt.Errorf("vendor controls aren't available on this platform yet (macOS only)")
	}
	cs, err := in.Controls()
	if err != nil {
		return err
	}
	unit, ok := unitFor(cs, instaModeGUID)
	if !ok {
		return fmt.Errorf("%s has no Insta360 mode unit (GUID %s)", n.Name, instaModeGUID)
	}
	flagUnit, hasFlag := unitFor(cs, instaFlagGUID)

	l, err := in.Read(unit, instaModeSelector, uvc.GetLen, 2)
	if err != nil || len(l) < 2 {
		return fmt.Errorf("GET_LEN: %v", err)
	}
	size := int(l[0]) | int(l[1])<<8
	if size < 2 {
		return fmt.Errorf("mode control is only %d bytes", size)
	}
	cur, err := in.Read(unit, instaModeSelector, uvc.GetCur, size)
	if err != nil || len(cur) != size {
		return fmt.Errorf("GET_CUR: %v (%d of %d bytes)", err, len(cur), size)
	}
	name, known := knownModes[cur[0]]
	if !known {
		return fmt.Errorf("current mode byte 0x%02x is not a known mode; not writing", cur[0])
	}
	report := func(label string, v []byte) {
		flag := "?"
		if hasFlag {
			if f, err := in.Read(flagUnit, instaFlagSelector, uvc.GetCur, 1); err == nil && len(f) == 1 {
				flag = fmt.Sprintf("%02x", f[0])
			}
		}
		fmt.Printf("%-7s mode byte 0x%02x (%s), flag byte 0x%02x; unit %d/%d = %s\n", label, v[0], knownModes[v[0]], v[1], flagUnit, instaFlagSelector, flag)
	}
	report("before", cur)

	want := instaModeNormal
	if on {
		want = instaModeTracking
	}
	if cur[0] == want && cur[1] == 0 {
		fmt.Printf("already %s; nothing written\n", name)
		return nil
	}
	next := append([]byte(nil), cur...)
	next[0], next[1] = want, 0x00
	if err := w.Write(unit, instaModeSelector, next); err != nil {
		return err
	}
	// The camera reads 0xff while it switches modes (seen on the Link 2
	// Pro, about a second); wait for it to settle.
	var after []byte
	start := time.Now()
	for {
		after, err = in.Read(unit, instaModeSelector, uvc.GetCur, size)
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
