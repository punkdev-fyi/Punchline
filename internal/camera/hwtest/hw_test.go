package hwtest

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/insta360"
	"github.com/thescottbot/punchline/internal/camera/powerconf"
	"github.com/thescottbot/punchline/internal/camera/streamcam"
	"github.com/thescottbot/punchline/internal/uvc"
)

// maxCommand bounds one absolute zoom command. Measured: < 1 ms on the
// Link 2 Pro (macOS), 1-26 ms on the C200 (Windows).
const maxCommand = 100 * time.Millisecond

func TestRealCameras(t *testing.T) {
	if os.Getenv("PUNCHLINE_HW") != "1" {
		t.Skip("set PUNCHLINE_HW=1 with a supported camera connected")
	}
	backend := uvc.System()
	adapters := []camera.Adapter{powerconf.New(backend), streamcam.New(backend), insta360.New(backend)}
	found := 0
	for _, adapter := range adapters {
		infos, err := adapter.Discover()
		if err != nil {
			t.Fatalf("%s discover: %v", adapter.Name(), err)
		}
		for _, info := range infos {
			found++
			t.Run(info.Name, func(t *testing.T) { exercise(t, adapter, info) })
		}
	}
	if found == 0 {
		t.Fatal("no supported camera connected")
	}
}

func exercise(t *testing.T, adapter camera.Adapter, info camera.DeviceInfo) {
	started := time.Now()
	device, err := adapter.Open(info.ID)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Logf("%s: opened in %v; %s", info.ID, time.Since(started), device.Capability().Description)
	defer device.Close()
	defer device.SetMagnification(1) // leave normal framing

	capability := device.Capability()
	if capability != (camera.ZoomCapability{MaxMagnification: info.Zoom.MaxMagnification, HalfwayMagnification: info.Zoom.HalfwayMagnification, Description: capability.Description}) {
		t.Errorf("open capability %+v differs from discovery %+v", capability, info.Zoom)
	}
	levels := []float64{1}
	if capability.HalfwayMagnification > 0 {
		levels = append(levels, capability.HalfwayMagnification)
	}
	levels = append(levels, capability.MaxMagnification, 1)
	for _, magnification := range levels {
		started := time.Now()
		if err := device.SetMagnification(magnification); err != nil {
			t.Fatalf("set %gx: %v", magnification, err)
		}
		took := time.Since(started)
		got, err := device.Magnification()
		if err != nil {
			t.Fatalf("read back after %gx: %v", magnification, err)
		}
		// Allow one raw step of rounding over the whole range.
		if math.Abs(got-magnification) > 0.02*capability.MaxMagnification {
			t.Errorf("set %gx, read back %.3fx", magnification, got)
		}
		if took > maxCommand {
			t.Errorf("set %gx took %v (> %v)", magnification, took, maxCommand)
		}
		t.Logf("  %gx: command %v, read back %.3fx", magnification, took, got)
		time.Sleep(300 * time.Millisecond) // visible on a preview
	}
}
