package main

import (
	"slices"
	"testing"

	"github.com/thescottbot/punchline/internal/app"
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/insta360"
	"github.com/thescottbot/punchline/internal/camera/uvcadapter"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/settings"
	"github.com/thescottbot/punchline/internal/uvc"
	"github.com/thescottbot/punchline/internal/uvc/uvcfake"
)

type anyKey struct{}

func (anyKey) Register(hotkey.Action, hotkey.Key) error { return nil }
func (anyKey) Unregister(hotkey.Action)                 {}

// link2Pro is one Link 2 Pro in a port. attachment changes at each plugging in.
func link2Pro(port, attachment string) uvc.Node {
	return uvc.Node{Path: attachment, VendorID: 0x2e1a, ProductID: 0x4c06, Name: "Link 2 Pro", StableID: "2e1a:4c06@" + port}
}

type desk struct {
	t       *testing.T
	backend *uvcfake.Backend
	core    *app.Core
}

func newDesk(t *testing.T, chosen settings.Settings, connected ...uvc.Node) *desk {
	d := &desk{t: t, backend: &uvcfake.Backend{Range: uvc.Range{Min: 100, Max: 400, Step: 1, Default: 100}}}
	d.core = app.New(app.Options{Adapters: []camera.Adapter{insta360.New(d.backend)}, Registrar: anyKey{}, Settings: chosen,
		Unsupported: func() []string { return uvcadapter.Unsupported(d.backend, insta360.Link2Pro) }})
	t.Cleanup(d.core.Shutdown)
	d.plug(connected...)
	return d
}

func (d *desk) plug(connected ...uvc.Node) {
	d.backend.SetNodes(connected...)
	d.core.Rescan()
}

func (d *desk) expect(when string, status app.Status, opened ...string) {
	d.t.Helper()
	if shown := d.core.Snapshot(); shown.Status != status {
		d.t.Errorf("%s: status %v (%s); want %v", when, shown.Status, shown.Selected.ID, status)
	}
	if got := d.backend.Opened(); !slices.Equal(got, opened) {
		d.t.Errorf("%s: opened %q; want %q", when, got, opened)
	}
}

// DCU-017: a twin coming or going does not lose the chosen camera.
func TestChosenCameraSurvivesItsTwin(t *testing.T) {
	overridden := settings.Defaults()
	overridden.CameraZoom["insta360:2e1a:4c06"] = settings.ZoomOverride{CloseUp: 3}
	d := newDesk(t, overridden, link2Pro("one", "a1"))
	d.expect("alone", app.StatusConnected, "a1")
	d.plug(link2Pro("one", "a1"), link2Pro("two", "b1"))
	d.expect("twin arrives", app.StatusConnected, "a1")
	if level, _ := d.core.Target(hotkey.CloseUp); level != 3 {
		t.Errorf("close-up beside a twin is %gx; want the camera's own 3x", level)
	}
	d.plug(link2Pro("one", "a1"))
	d.expect("twin leaves", app.StatusConnected, "a1")
	d.plug()
	d.plug(link2Pro("three", "a2"))
	d.expect("moved to another port, alone", app.StatusConnected, "a1", "a2")
}

// DCU-003: the twin never takes over from the chosen camera.
func TestTwinDoesNotTakeOver(t *testing.T) {
	d := newDesk(t, settings.Defaults(), link2Pro("one", "a1"))
	d.plug(link2Pro("one", "a1"), link2Pro("two", "b1"))
	d.plug(link2Pro("two", "b1"))
	d.expect("only the twin is left", app.StatusWaiting, "a1")
	d.plug(link2Pro("one", "a2"), link2Pro("two", "b1"))
	d.expect("chosen one returns", app.StatusConnected, "a1", "a2")
}

// Both present at start, with nothing to say which was chosen.
func TestTwinsAtStartNeedAChoice(t *testing.T) {
	chosen := settings.Defaults()
	chosen.PreferredCamera = "insta360:2e1a:4c06"
	d := newDesk(t, chosen, link2Pro("one", "a1"), link2Pro("two", "b1"))
	d.expect("start", app.StatusSelectCamera)
	if offered := d.core.Snapshot().Cameras; len(offered) != 2 {
		t.Errorf("offers %d cameras; want the two that are there", len(offered))
	}
	d.core.SelectCamera("insta360:2e1a:4c06@two")
	d.core.Rescan()
	d.expect("second chosen", app.StatusConnected, "b1")
}

// DCU-018: a camera replugged between two looks is connected again.
func TestQuickReplugReconnects(t *testing.T) {
	d := newDesk(t, settings.Defaults(), link2Pro("one", "a1"))
	d.plug(link2Pro("one", "a2"))
	d.expect("replugged", app.StatusConnected, "a1", "a2")
}

// DCU-003: a camera that is not supported is named.
func TestUnsupportedCameraIsNamed(t *testing.T) {
	d := newDesk(t, settings.Defaults(), uvc.Node{Path: "x", VendorID: 0x1234, ProductID: 1, Name: "Other Webcam", StableID: "1234:0001:S"})
	d.expect("only an unsupported camera", app.StatusNoCamera)
	if named := d.core.Snapshot().Unsupported; !slices.Equal(named, []string{"Other Webcam"}) {
		t.Errorf("names %q", named)
	}
}
