package main

import (
	"errors"
	"testing"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/insta360"
	"github.com/thescottbot/punchline/internal/camera/powerconf"
	"github.com/thescottbot/punchline/internal/camera/streamcam"
	"github.com/thescottbot/punchline/internal/uvc"
	"github.com/thescottbot/punchline/internal/uvc/uvcfake"
)

// The supported models' zoom levels, as discovered and as raw commands. These
// pin the per-model numbers the menu and hotkeys depend on.
func TestModels(t *testing.T) {
	cases := []struct {
		name            string
		adapter         func(uvc.Backend) camera.Adapter
		vendor, product uint16
		raw             uvc.Range
		max, half       float64
		wantID          string
		rawAtLevels     map[float64]int32
	}{
		{
			name: "Insta360 Link 2 Pro", adapter: insta360.New, vendor: 0x2e1a, product: 0x4c06,
			raw: uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100}, max: 4, half: 2,
			wantID:      "insta360:2e1a:4c06",
			rawAtLevels: map[float64]int32{1: 100, 2: 200, 4: 400},
		},
		{
			name: "Anker PowerConf C200", adapter: powerconf.New, vendor: 0x291a, product: 0x3369,
			raw: uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100}, max: 4, half: 0,
			wantID:      "powerconf:291a:3369:SER",
			rawAtLevels: map[float64]int32{1: 100, 4: 400},
		},
		{
			name: "Logitech StreamCam", adapter: streamcam.New, vendor: 0x046d, product: 0x0893,
			raw: uvc.Range{Min: 100, Max: 200, Step: 1, Default: 100}, max: 2, half: 0,
			wantID:      "streamcam:046d:0893:SER",
			rawAtLevels: map[float64]int32{1: 100, 2: 200},
		},
	}
	for _, example := range cases {
		t.Run(example.name, func(t *testing.T) {
			stable := example.wantID[len(example.adapter(&uvcfake.Backend{}).Name())+1:]
			backend := &uvcfake.Backend{
				Nodes: []uvc.Node{
					{Path: "other", Name: "Something else", VendorID: 0x1234, ProductID: 0x5678, StableID: "1234:5678:X"},
					{Path: "cam", Name: example.name, VendorID: example.vendor, ProductID: example.product, StableID: stable},
				},
				Range: example.raw,
			}
			opened := example.adapter(backend)
			infos, err := opened.Discover()
			if err != nil || len(infos) != 1 {
				t.Fatalf("discover: %v %+v", err, infos)
			}
			info := infos[0]
			if string(info.ID) != example.wantID || info.Model != example.name {
				t.Errorf("info %+v", info)
			}
			if info.Zoom.MaxMagnification != example.max || info.Zoom.HalfwayMagnification != example.half {
				t.Errorf("discovered zoom %+v; want max %g halfway %g", info.Zoom, example.max, example.half)
			}
			device, err := opened.Open(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer device.Close()
			if capability := device.Capability(); capability.MaxMagnification != example.max || capability.HalfwayMagnification != example.half {
				t.Errorf("capability %+v", capability)
			}
			for level, want := range example.rawAtLevels {
				before := len(backend.Sets())
				if err := device.SetMagnification(level); err != nil {
					t.Fatal(err)
				}
				if got := backend.Sets()[before]; got != want {
					t.Errorf("%gx -> raw %d; want %d", level, got, want)
				}
				if magnification, _ := device.Magnification(); magnification != level {
					t.Errorf("read back %gx; want %gx", magnification, level)
				}
			}
		})
	}
}

func TestAllModelsWiredIn(t *testing.T) {
	got := map[string]bool{}
	for _, adapter := range adapters() {
		got[adapter.Name()] = true
	}
	for _, want := range []string{"powerconf", "streamcam", "insta360"} {
		if !got[want] {
			t.Errorf("adapter %q not wired into the app", want)
		}
	}
}

// The Insta360 model switches tracking by read-modify-write of its vendor
// mode control: only bytes 0-1 change, the rest (live state) is kept, and
// the write is the control's exact length. Other models have no tracking.
func TestInsta360Tracking(t *testing.T) {
	const guid = "faf1672d-b71b-4793-8c91-7b1c9b7f95f8"
	mode := make([]byte, 61) // the Link 2 Pro's size on firmware v0.2.9.8
	copy(mode[38:], []byte{0x62, 0xff, 0xff, 0xff, 0x0a})
	mode[60] = 0x01
	backend := &uvcfake.Backend{
		Nodes:          []uvc.Node{{Path: "cam", Name: "Insta360 Link 2 Pro", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:          uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100},
		Extensions:     []uvc.Extension{{Unit: 10, GUID: "e307e649-4618-a3ff-82fc-2d8b5f216773"}, {Unit: 9, GUID: guid}},
		VendorControls: map[[2]uint8][]byte{{9, 2}: mode},
	}
	adapter := insta360.New(backend)
	infos, _ := adapter.Discover()
	if len(infos) != 1 || !infos[0].Zoom.Tracking {
		t.Fatalf("tracking not discovered: %+v", infos)
	}
	device, err := adapter.Open(infos[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	tracker, ok := device.(camera.Tracker)
	if !ok || !device.Capability().Tracking {
		t.Fatal("device is not a Tracker")
	}
	for _, on := range []bool{true, false, true} {
		if err := tracker.SetTracking(on); err != nil {
			t.Fatal(err)
		}
		written := backend.Writes()
		got := written[len(written)-1]
		want := append([]byte(nil), mode...)
		if on {
			want[0] = 0x01
		}
		if string(got) != string(want) {
			t.Fatalf("on=%v wrote % x\nwant % x", on, got, want)
		}
	}

	// Models without a tracking control don't offer it.
	powerConf := powerconf.New(&uvcfake.Backend{
		Nodes: []uvc.Node{{Path: "p", VendorID: 0x291a, ProductID: 0x3369, StableID: "291a:3369:S"}},
		Range: uvc.Range{Min: 100, Max: 400, Step: 1},
	})
	powerConfInfos, _ := powerConf.Discover()
	powerConfDevice, _ := powerConf.Open(powerConfInfos[0].ID)
	if powerConfInfos[0].Zoom.Tracking || powerConfDevice.Capability().Tracking {
		t.Error("PowerConf reports tracking")
	}
	if err := powerConfDevice.(camera.Tracker).SetTracking(true); !errors.Is(err, camera.ErrUnsupported) {
		t.Errorf("PowerConf SetTracking: %v", err)
	}
}

func TestTrackingWithoutVendorUnit(t *testing.T) {
	backend := &uvcfake.Backend{
		Nodes: []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range: uvc.Range{Min: 100, Max: 400, Step: 1},
	}
	adapter := insta360.New(backend)
	infos, _ := adapter.Discover()
	device, _ := adapter.Open(infos[0].ID)
	if err := device.(camera.Tracker).SetTracking(true); !errors.Is(err, camera.ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if len(backend.Writes()) != 0 {
		t.Fatal("wrote without the vendor unit")
	}
}

// ToggleTracking reads the camera's real mode each time: it flips what the
// camera is doing now, ignores presses while the camera is switching, and
// treats other modes (whiteboard...) as off.
func TestInsta360ToggleTracking(t *testing.T) {
	mode := make([]byte, 61)
	backend := &uvcfake.Backend{
		Nodes:          []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:          uvc.Range{Min: 100, Max: 400, Step: 1},
		Extensions:     []uvc.Extension{{Unit: 9, GUID: "faf1672d-b71b-4793-8c91-7b1c9b7f95f8"}},
		VendorControls: map[[2]uint8][]byte{{9, 2}: mode},
	}
	adapter := insta360.New(backend)
	infos, _ := adapter.Discover()
	device, _ := adapter.Open(infos[0].ID)
	tracker := device.(camera.Tracker)
	modeByte := func() byte { written := backend.Writes(); return written[len(written)-1][0] }

	if on, err := tracker.ToggleTracking(); err != nil || !on || modeByte() != 0x01 {
		t.Fatalf("normal -> %v %v %02x", on, err, modeByte())
	}
	if on, err := tracker.ToggleTracking(); err != nil || on || modeByte() != 0x00 {
		t.Fatalf("tracking -> %v %v %02x", on, err, modeByte())
	}
	// Mid-switch: refused, nothing written.
	backend.VendorControls[[2]uint8{9, 2}][0] = 0xff
	expected := len(backend.Writes())
	if _, err := tracker.ToggleTracking(); !errors.Is(err, camera.ErrBusy) || len(backend.Writes()) != expected {
		t.Fatalf("switching: %v, %d writes", err, len(backend.Writes())-expected)
	}
	// Whiteboard (04 01) counts as not tracking: a press turns tracking on.
	backend.VendorControls[[2]uint8{9, 2}][0], backend.VendorControls[[2]uint8{9, 2}][1] = 0x04, 0x01
	if on, err := tracker.ToggleTracking(); err != nil || !on || modeByte() != 0x01 {
		t.Fatalf("whiteboard -> %v %v %02x", on, err, modeByte())
	}
}

// The Insta360's gesture toggle: off clears the bitmask and remembers it;
// on restores exactly what was on, or all three gestures the first time.
func TestInsta360ToggleGestures(t *testing.T) {
	const guid = "faf1672d-b71b-4793-8c91-7b1c9b7f95f8"
	backend := &uvcfake.Backend{
		Nodes:          []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:          uvc.Range{Min: 100, Max: 400, Step: 1},
		Extensions:     []uvc.Extension{{Unit: 9, GUID: guid}},
		VendorControls: map[[2]uint8][]byte{{9, 5}: {0x0a}}, // palm (tracking) + V (whiteboard) on
	}
	adapter := insta360.New(backend)
	infos, _ := adapter.Discover()
	if !infos[0].Zoom.Gestures {
		t.Fatal("gestures not discovered")
	}
	device, _ := adapter.Open(infos[0].ID)
	controller, ok := device.(camera.GestureController)
	if !ok {
		t.Fatal("not a GestureController")
	}
	currentMask := func() byte { return backend.VendorControls[[2]uint8{9, 5}][0] }
	if on, err := controller.ToggleGestures(); err != nil || on || currentMask() != 0x00 {
		t.Fatalf("off: %v %v %02x", on, err, currentMask())
	}
	if on, err := controller.ToggleGestures(); err != nil || !on || currentMask() != 0x0a {
		t.Fatalf("on restores 0a: %v %v %02x", on, err, currentMask())
	}

	// A fresh device finding everything off switches all three on.
	backend.VendorControls[[2]uint8{9, 5}] = []byte{0x00}
	reopened, _ := adapter.Open(infos[0].ID)
	if on, err := reopened.(camera.GestureController).ToggleGestures(); err != nil || !on || currentMask() != 0x0e {
		t.Fatalf("first on: %v %v %02x", on, err, currentMask())
	}
	for _, written := range backend.Writes() {
		if len(written) != 1 {
			t.Fatalf("gesture write of %d bytes", len(written))
		}
	}
}

// Where the platform cannot send vendor commands, tracking and gestures are not
// offered, before or after the camera is opened. Zoom is unaffected (DCU-016).
func TestInsta360WithoutVendorControlsOffersOnlyZoom(t *testing.T) {
	backend := &uvcfake.Backend{
		Nodes:                 []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:                 uvc.Range{Min: 100, Max: 400, Step: 1},
		WithoutVendorControls: true,
	}
	adapter := insta360.New(backend)
	discovered, err := adapter.Discover()
	if err != nil || len(discovered) != 1 {
		t.Fatalf("discover: %v %+v", err, discovered)
	}
	opened, err := adapter.Open(discovered[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	for when, capability := range map[string]camera.ZoomCapability{
		"discovered": discovered[0].Zoom, "opened": opened.Capability(),
	} {
		if capability.Tracking || capability.Gestures {
			t.Errorf("%s: offers tracking %v, gestures %v", when, capability.Tracking, capability.Gestures)
		}
		if capability.MaxMagnification != 4 || capability.HalfwayMagnification != 2 {
			t.Errorf("%s: zoom levels changed: %+v", when, capability)
		}
	}
}
