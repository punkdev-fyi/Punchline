package uvc

import (
	"strings"
	"testing"
)

func TestParseVideoControl(t *testing.T) {
	descriptor := []byte{
		9, 0x02, 0, 0, 2, 1, 0, 0x80, 250, // configuration (wTotalLength not checked)
		8, 0x0b, 0, 2, 0x0e, 0x03, 0, 0, // interface association
		9, usbDescInterface, 0, 0, 1, 0x0e, 0x01, 0, 0, // VC interface 0
		13, csInterface, 0x01, 0x00, 0x01, 0, 0, 0, 0, 0, 0, 1, 1, // VC header
		// camera terminal ID 1, bControlSize 3, bmControls 0x0a 0x02 0x00 (zoom absolute = bit 9)
		18, csInterface, vcInputTerminal, 1, 0x01, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0x0a, 0x02, 0x00,
		9, usbDescInterface, 1, 0, 0, 0x0e, 0x02, 0, 0, // VS interface 1
		9, usbDescInterface, 2, 0, 0, 0x0e, 0x01, 0, 0, // second VC interface, no zoom
		18, csInterface, vcInputTerminal, 5, 0x01, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0xff, 0x00, 0x00,
		9, usbDescInterface, 3, 0, 0, 0x01, 0x01, 0, 0, // audio control: ignored
		8, csInterface, vcInputTerminal, 9, 0x01, 0x02, 0, 0, // not in a VC interface
	}
	got := parseVideoControl(descriptor)
	want := []videoFunction{
		{Interface: 0, HasCamera: true, TerminalID: 1, Zoom: true},
		{Interface: 2, HasCamera: true, TerminalID: 5, Zoom: false},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestParseVideoControlTruncated(t *testing.T) {
	descriptor := []byte{9, usbDescInterface, 0, 0, 1, 0x0e, 0x01, 0, 0, 18, csInterface, vcInputTerminal, 1}
	got := parseVideoControl(descriptor)
	if len(got) != 1 || got[0].HasCamera {
		t.Fatalf("got %+v", got)
	}
}

func TestParseControls(t *testing.T) {
	extensionUnit := []byte{
		26, csInterface, vcExtensionUnit, 6, // unit 6
		0x78, 0x56, 0x34, 0x12, 0xbc, 0x9a, 0xf0, 0xde, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, // GUID
		5, 1, 3, // 5 controls, 1 input pin (from unit 3)
		2, 0x1f, 0x00, // bControlSize 2, selectors 1-5
		0, // iExtension
	}
	descriptor := []byte{
		9, usbDescInterface, 0, 0, 1, 0x0e, 0x01, 0, 0,
		// camera terminal 1: AE mode (bit 1), exposure abs (3), zoom abs (9), pantilt abs (11), privacy (18)
		18, csInterface, vcInputTerminal, 1, 0x01, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0x0a, 0x0a, 0x04,
		// processing unit 3: brightness (0), gain (9)
		11, csInterface, vcProcessingUnit, 3, 1, 0, 0, 2, 0x01, 0x02, 0,
	}
	descriptor = append(descriptor, extensionUnit...)
	got := parseControls(descriptor)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	advertised := got[0]
	expectedCamera := []string{"Auto-Exposure Mode", "Exposure Time (Absolute)", "Zoom (Absolute)", "PanTilt (Absolute)", "Privacy"}
	if advertised.CameraTerminal != 1 || strings.Join(advertised.Camera, ",") != strings.Join(expectedCamera, ",") {
		t.Errorf("camera %d %v", advertised.CameraTerminal, advertised.Camera)
	}
	if advertised.ProcessingUnit != 3 || strings.Join(advertised.Processing, ",") != "Brightness,Gain" {
		t.Errorf("processing %d %v", advertised.ProcessingUnit, advertised.Processing)
	}
	if len(advertised.Extensions) != 1 {
		t.Fatalf("%+v", advertised.Extensions)
	}
	extension := advertised.Extensions[0]
	if extension.Unit != 6 || extension.GUID != "12345678-9abc-def0-0102-030405060708" || extension.Controls != 5 || extension.Bitmap != 0x1f {
		t.Errorf("%+v", extension)
	}
	if !advertised.Has("Privacy") || !advertised.Has("Gain") || advertised.Has("Focus (Absolute)") {
		t.Error("Has")
	}
	// Truncated descriptors don't panic.
	for n := range descriptor {
		parseControls(descriptor[:n])
	}
}
