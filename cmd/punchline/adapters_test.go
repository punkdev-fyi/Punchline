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
		name        string
		adapter     func(uvc.Backend) camera.Adapter
		vid, pid    uint16
		raw         uvc.Range
		max, half   float64
		wantID      string
		rawAtLevels map[float64]int32
	}{
		{
			name: "Insta360 Link 2 Pro", adapter: insta360.New, vid: 0x2e1a, pid: 0x4c06,
			raw: uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100}, max: 4, half: 2,
			wantID:      "insta360:2e1a:4c06",
			rawAtLevels: map[float64]int32{1: 100, 2: 200, 4: 400},
		},
		{
			name: "Anker PowerConf C200", adapter: powerconf.New, vid: 0x291a, pid: 0x3369,
			raw: uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100}, max: 4, half: 0,
			wantID:      "powerconf:291a:3369:SER",
			rawAtLevels: map[float64]int32{1: 100, 4: 400},
		},
		{
			name: "Logitech StreamCam", adapter: streamcam.New, vid: 0x046d, pid: 0x0893,
			raw: uvc.Range{Min: 100, Max: 200, Step: 1, Default: 100}, max: 2, half: 0,
			wantID:      "streamcam:046d:0893:SER",
			rawAtLevels: map[float64]int32{1: 100, 2: 200},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stable := c.wantID[len(c.adapter(&uvcfake.Backend{}).Name())+1:]
			fb := &uvcfake.Backend{
				Nodes: []uvc.Node{
					{Path: "other", Name: "Something else", VendorID: 0x1234, ProductID: 0x5678, StableID: "1234:5678:X"},
					{Path: "cam", Name: c.name, VendorID: c.vid, ProductID: c.pid, StableID: stable},
				},
				Range: c.raw,
			}
			a := c.adapter(fb)
			infos, err := a.Discover()
			if err != nil || len(infos) != 1 {
				t.Fatalf("discover: %v %+v", err, infos)
			}
			info := infos[0]
			if string(info.ID) != c.wantID || info.Model != c.name {
				t.Errorf("info %+v", info)
			}
			if info.Zoom.MaxMagnification != c.max || info.Zoom.HalfwayMagnification != c.half {
				t.Errorf("discovered zoom %+v; want max %g halfway %g", info.Zoom, c.max, c.half)
			}
			d, err := a.Open(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if cp := d.Capability(); cp.MaxMagnification != c.max || cp.HalfwayMagnification != c.half {
				t.Errorf("capability %+v", cp)
			}
			for mag, want := range c.rawAtLevels {
				before := len(fb.Sets())
				if err := d.SetMagnification(mag); err != nil {
					t.Fatal(err)
				}
				if got := fb.Sets()[before]; got != want {
					t.Errorf("%gx -> raw %d; want %d", mag, got, want)
				}
				if m, _ := d.Magnification(); m != mag {
					t.Errorf("read back %gx; want %gx", m, mag)
				}
			}
		})
	}
}

func TestAllModelsWiredIn(t *testing.T) {
	got := map[string]bool{}
	for _, a := range adapters() {
		got[a.Name()] = true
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
	fb := &uvcfake.Backend{
		Nodes:      []uvc.Node{{Path: "cam", Name: "Insta360 Link 2 Pro", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:      uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100},
		Extensions: []uvc.Extension{{Unit: 10, GUID: "e307e649-4618-a3ff-82fc-2d8b5f216773"}, {Unit: 9, GUID: guid}},
		XU:         map[[2]uint8][]byte{{9, 2}: mode},
	}
	a := insta360.New(fb)
	infos, _ := a.Discover()
	if len(infos) != 1 || !infos[0].Zoom.Tracking {
		t.Fatalf("tracking not discovered: %+v", infos)
	}
	d, err := a.Open(infos[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := d.(camera.Tracker)
	if !ok || !d.Capability().Tracking {
		t.Fatal("device is not a Tracker")
	}
	for _, on := range []bool{true, false, true} {
		if err := tr.SetTracking(on); err != nil {
			t.Fatal(err)
		}
		w := fb.Writes()
		got := w[len(w)-1]
		want := append([]byte(nil), mode...)
		if on {
			want[0] = 0x01
		}
		if string(got) != string(want) {
			t.Fatalf("on=%v wrote % x\nwant % x", on, got, want)
		}
	}

	// Models without a tracking control don't offer it.
	pc := powerconf.New(&uvcfake.Backend{
		Nodes: []uvc.Node{{Path: "p", VendorID: 0x291a, ProductID: 0x3369, StableID: "291a:3369:S"}},
		Range: uvc.Range{Min: 100, Max: 400, Step: 1},
	})
	pinfos, _ := pc.Discover()
	pd, _ := pc.Open(pinfos[0].ID)
	if pinfos[0].Zoom.Tracking || pd.Capability().Tracking {
		t.Error("PowerConf reports tracking")
	}
	if err := pd.(camera.Tracker).SetTracking(true); !errors.Is(err, camera.ErrUnsupported) {
		t.Errorf("PowerConf SetTracking: %v", err)
	}
}

func TestTrackingWithoutVendorUnit(t *testing.T) {
	fb := &uvcfake.Backend{
		Nodes: []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range: uvc.Range{Min: 100, Max: 400, Step: 1},
	}
	a := insta360.New(fb)
	infos, _ := a.Discover()
	d, _ := a.Open(infos[0].ID)
	if err := d.(camera.Tracker).SetTracking(true); !errors.Is(err, camera.ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if len(fb.Writes()) != 0 {
		t.Fatal("wrote without the vendor unit")
	}
}

// ToggleTracking reads the camera's real mode each time: it flips what the
// camera is doing now, ignores presses while the camera is switching, and
// treats other modes (whiteboard...) as off.
func TestInsta360ToggleTracking(t *testing.T) {
	mode := make([]byte, 61)
	fb := &uvcfake.Backend{
		Nodes:      []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:      uvc.Range{Min: 100, Max: 400, Step: 1},
		Extensions: []uvc.Extension{{Unit: 9, GUID: "faf1672d-b71b-4793-8c91-7b1c9b7f95f8"}},
		XU:         map[[2]uint8][]byte{{9, 2}: mode},
	}
	a := insta360.New(fb)
	infos, _ := a.Discover()
	d, _ := a.Open(infos[0].ID)
	tr := d.(camera.Tracker)
	modeByte := func() byte { w := fb.Writes(); return w[len(w)-1][0] }

	if on, err := tr.ToggleTracking(); err != nil || !on || modeByte() != 0x01 {
		t.Fatalf("normal -> %v %v %02x", on, err, modeByte())
	}
	if on, err := tr.ToggleTracking(); err != nil || on || modeByte() != 0x00 {
		t.Fatalf("tracking -> %v %v %02x", on, err, modeByte())
	}
	// Mid-switch: refused, nothing written.
	fb.XU[[2]uint8{9, 2}][0] = 0xff
	n := len(fb.Writes())
	if _, err := tr.ToggleTracking(); !errors.Is(err, camera.ErrBusy) || len(fb.Writes()) != n {
		t.Fatalf("switching: %v, %d writes", err, len(fb.Writes())-n)
	}
	// Whiteboard (04 01) counts as not tracking: a press turns tracking on.
	fb.XU[[2]uint8{9, 2}][0], fb.XU[[2]uint8{9, 2}][1] = 0x04, 0x01
	if on, err := tr.ToggleTracking(); err != nil || !on || modeByte() != 0x01 {
		t.Fatalf("whiteboard -> %v %v %02x", on, err, modeByte())
	}
}

// The Insta360's gesture toggle: off clears the bitmask and remembers it;
// on restores exactly what was on, or all three gestures the first time.
func TestInsta360ToggleGestures(t *testing.T) {
	const guid = "faf1672d-b71b-4793-8c91-7b1c9b7f95f8"
	fb := &uvcfake.Backend{
		Nodes:      []uvc.Node{{Path: "cam", VendorID: 0x2e1a, ProductID: 0x4c06, StableID: "2e1a:4c06"}},
		Range:      uvc.Range{Min: 100, Max: 400, Step: 1},
		Extensions: []uvc.Extension{{Unit: 9, GUID: guid}},
		XU:         map[[2]uint8][]byte{{9, 5}: {0x0a}}, // palm (tracking) + V (whiteboard) on
	}
	a := insta360.New(fb)
	infos, _ := a.Discover()
	if !infos[0].Zoom.Gestures {
		t.Fatal("gestures not discovered")
	}
	d, _ := a.Open(infos[0].ID)
	gc, ok := d.(camera.GestureController)
	if !ok {
		t.Fatal("not a GestureController")
	}
	cur := func() byte { return fb.XU[[2]uint8{9, 5}][0] }
	if on, err := gc.ToggleGestures(); err != nil || on || cur() != 0x00 {
		t.Fatalf("off: %v %v %02x", on, err, cur())
	}
	if on, err := gc.ToggleGestures(); err != nil || !on || cur() != 0x0a {
		t.Fatalf("on restores 0a: %v %v %02x", on, err, cur())
	}

	// A fresh device finding everything off switches all three on.
	fb.XU[[2]uint8{9, 5}] = []byte{0x00}
	d2, _ := a.Open(infos[0].ID)
	if on, err := d2.(camera.GestureController).ToggleGestures(); err != nil || !on || cur() != 0x0e {
		t.Fatalf("first on: %v %v %02x", on, err, cur())
	}
	for _, w := range fb.Writes() {
		if len(w) != 1 {
			t.Fatalf("gesture write of %d bytes", len(w))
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
