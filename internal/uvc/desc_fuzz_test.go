package uvc

import "testing"

// A descriptor comes from whatever is plugged in, so neither parser may read
// past it, and both must agree on the video control interfaces it holds.
func FuzzDescriptorParsers(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{9, usbDescInterface, 0, 0, 1, 0x0e, 0x01, 0, 0,
		18, csInterface, vcInputTerminal, 1, 0x01, 0x02, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0x0a, 0x0a, 0x04,
		11, csInterface, vcProcessingUnit, 3, 1, 0, 0, 2, 0x01, 0x02, 0,
		26, csInterface, vcExtensionUnit, 6, 0x78, 0x56, 0x34, 0x12, 0xbc, 0x9a, 0xf0, 0xde,
		0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 5, 1, 3, 2, 0x1f, 0x00, 0})
	f.Fuzz(func(t *testing.T, descriptor []byte) {
		functions, controls := parseVideoControl(descriptor), parseControls(descriptor)
		if len(functions) != len(controls) {
			t.Fatalf("%d interfaces by one parser, %d by the other", len(functions), len(controls))
		}
		for index := range functions {
			if functions[index].Interface != controls[index].Interface {
				t.Fatalf("interface %d is number %d by one parser, %d by the other",
					index, functions[index].Interface, controls[index].Interface)
			}
			if functions[index].Zoom && !functions[index].HasCamera {
				t.Fatal("zoom without a camera")
			}
		}
	})
}
