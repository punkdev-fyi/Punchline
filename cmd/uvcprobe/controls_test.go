package main

import (
	"testing"

	"github.com/thescottbot/punchline/internal/uvc"
)

func TestDecoders(t *testing.T) {
	// pan +10°, tilt -30° in arc seconds, little-endian int32s.
	position := []byte{0xa0, 0x8c, 0x00, 0x00, 0x20, 0x5a, 0xfe, 0xff}
	if got := panTilt(position); got != "pan 10.0° tilt -30.0° (raw 36000, -108000)" {
		t.Error(got)
	}
	if privacy([]byte{0}) != "0 (open)" || privacy([]byte{1}) != "1 (closed)" {
		t.Error("privacy")
	}
	if got := exposureMode([]byte{0x09}); got != "0x09 [manual aperture priority]" {
		t.Error(got)
	}
	if got := exposure([]byte{0x9c, 0x00, 0, 0}); got != "156 (15.6 ms)" {
		t.Error(got)
	}
	if signed16([]byte{0xff, 0xff}) != "-1" || unsigned16([]byte{0x00, 0x01}) != "256" {
		t.Error("ints")
	}
	if list(nil) != "(none)" {
		t.Error("list")
	}
}

func TestXUFormatting(t *testing.T) {
	if infoText(0x03) != "[get,set]" || infoText(0x01) != "[get]" || infoText(0) != "[]" {
		t.Error(infoText(0x03))
	}
	if hexBytes([]byte{0x01, 0xab, 0x00}) != "01 ab 00" {
		t.Error(hexBytes([]byte{0x01, 0xab, 0x00}))
	}
}

func TestUnitFor(t *testing.T) {
	advertised := uvc.Controls{Extensions: []uvc.Extension{{Unit: 9, GUID: instaModeGUID}, {Unit: 11, GUID: instaFlagGUID}}}
	if unit, ok := unitFor(advertised, instaModeGUID); !ok || unit != 9 {
		t.Error(unit, ok)
	}
	if _, ok := unitFor(advertised, "nope"); ok {
		t.Error("unknown GUID found")
	}
	if knownModes[instaModeTracking] != "AI tracking" || knownModes[instaModeNormal] != "normal" {
		t.Error("modes")
	}
}
