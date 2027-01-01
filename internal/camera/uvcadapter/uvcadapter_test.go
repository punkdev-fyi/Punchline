package uvcadapter

import (
	"errors"
	"testing"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/uvc"
)

type fakeBackend struct {
	nodes  []uvc.Node
	limits uvc.Range
	sets   []int32
}

func (fake *fakeBackend) Enumerate() ([]uvc.Node, error) { return fake.nodes, nil }
func (fake *fakeBackend) Open(path string) (uvc.Control, error) {
	for _, node := range fake.nodes {
		if node.Path == path {
			return &fakeControl{fake: fake}, nil
		}
	}
	return nil, uvc.ErrNotFound
}

type fakeControl struct {
	fake    *fakeBackend
	current int32
}

func (fake *fakeControl) ZoomRange() (uvc.Range, error) { return fake.fake.limits, nil }
func (fake *fakeControl) Zoom() (int32, error)          { return fake.current, nil }
func (fake *fakeControl) SetZoom(value int32) error {
	fake.current = value
	fake.fake.sets = append(fake.fake.sets, value)
	return nil
}
func (fake *fakeControl) Close() error { return nil }

func TestDiscoverFiltersModelsAndMaps(t *testing.T) {
	backend := &fakeBackend{
		nodes: []uvc.Node{
			{Path: "a", Name: "Other", VendorID: 1, ProductID: 2, StableID: "0001:0002:x"},
			{Path: "b", Name: "Logitech StreamCam", VendorID: 0x046d, ProductID: 0x0893, StableID: "046d:0893:SER"},
		},
		limits: uvc.Range{Min: 100, Max: 200, Step: 1},
	}
	adapter := New("streamcam", backend, Model{Name: "Logitech StreamCam", VendorID: 0x046d, ProductID: 0x0893, MaxMagnification: 2})
	infos, err := adapter.Discover()
	if err != nil || len(infos) != 1 || infos[0].ID != "streamcam:046d:0893:SER" {
		t.Fatalf("%v %+v", err, infos)
	}
	device, err := adapter.Open(infos[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	device.SetMagnification(2)
	device.SetMagnification(1)
	device.SetMagnification(9)
	if got := backend.sets; len(got) != 3 || got[0] != 200 || got[1] != 100 || got[2] != 200 {
		t.Fatalf("sets %v", got)
	}
	if _, err := adapter.Open("streamcam:nope"); !errors.Is(err, camera.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestNoZoomRange(t *testing.T) {
	backend := &fakeBackend{nodes: []uvc.Node{{Path: "b", VendorID: 1, ProductID: 1, StableID: "s"}}}
	adapter := New("x", backend, Model{Name: "M", VendorID: 1, ProductID: 1, MaxMagnification: 2})
	if _, err := adapter.Open("x:s"); !errors.Is(err, camera.ErrZoomUnsupported) {
		t.Fatalf("got %v", err)
	}
}
