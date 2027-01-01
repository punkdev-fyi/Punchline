package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/thescottbot/punchline/internal/hotkey"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	loaded, problems, err := Load(filepath.Join(t.TempDir(), FileName))
	if err != nil || len(problems) != 0 {
		t.Fatal(err, problems)
	}
	if loaded.NormalKey != "F13" || loaded.HalfwayKey != "F15" || loaded.CloseUpKey != "F14" || loaded.TrackingKey != "F16" || loaded.GesturesKey != "F17" || !loaded.HotkeysEnabled || loaded.NormalZoom != 1 || loaded.HalfwayZoom != 0 || loaded.CloseUpZoom != 0 {
		t.Fatalf("%+v", loaded)
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", FileName)
	saved := Defaults()
	saved.NormalKey, saved.HalfwayKey, saved.CloseUpKey = "F20", "W", "Q"
	saved.HotkeysEnabled = false
	saved.PreferredCamera = "streamcam:046d:0893:X"
	saved.CloseUpZoom = 1.5
	saved.HalfwayZoom = 1.25
	saved.CameraZoom["streamcam:046d:0893:X"] = ZoomOverride{CloseUp: 2, Halfway: 1.5}
	if err := Save(path, saved); err != nil {
		t.Fatal(err)
	}
	loaded, problems, err := Load(path)
	if err != nil || len(problems) != 0 {
		t.Fatal(err, problems)
	}
	if loaded.NormalKey != "F20" || loaded.HalfwayKey != "W" || loaded.CloseUpKey != "Q" || loaded.HotkeysEnabled || loaded.PreferredCamera != saved.PreferredCamera ||
		loaded.CloseUpZoom != 1.5 || loaded.HalfwayZoom != 1.25 || loaded.CameraZoom["streamcam:046d:0893:X"] != (ZoomOverride{CloseUp: 2, Halfway: 1.5}) {
		t.Fatalf("%+v", loaded)
	}
}

func write(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInvalidFieldsFallBack(t *testing.T) {
	path := write(t, `{"version":1,"normalKey":"Shift","halfwayKey":"F18","closeUpKey":"f15","normalZoom":99,"closeUpZoom":"x","bogus":1,"hotkeysEnabled":false}`)
	loaded, problems, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.NormalKey != "F13" || loaded.CloseUpKey != "F15" || loaded.NormalZoom != 1 || loaded.CloseUpZoom != 0 || loaded.HotkeysEnabled {
		t.Fatalf("%+v", loaded)
	}
	if len(problems) != 4 {
		t.Fatalf("problems %q", problems)
	}
	for _, expected := range problems {
		if strings.Contains(expected, "Shift") {
			t.Fatal("problem leaks file content")
		}
	}
}

func TestDuplicateKeysReset(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"normalKey":"F14","closeUpKey":"F14"}`))
	if loaded.NormalKey != "F13" || loaded.CloseUpKey != "F14" || len(problems) != 1 {
		t.Fatalf("%+v %q", loaded, problems)
	}
}

// A settings file from before the halfway level, whose close-up key is F15,
// keeps its bindings; halfway moves to the next free F-key.
func TestHalfwayKeyMovedOffClash(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"normalKey":"F13","closeUpKey":"F15"}`))
	// Halfway moves to F16, pushing tracking (default F16) to F17, which
	// pushes gestures (default F17) to F18.
	if loaded.NormalKey != "F13" || loaded.CloseUpKey != "F15" || loaded.HalfwayKey != "F16" || loaded.TrackingKey != "F17" || loaded.GesturesKey != "F18" || len(problems) != 3 {
		t.Fatalf("%+v %q", loaded, problems)
	}
	if err := loaded.Bindings().Validate(); err != nil {
		t.Fatal(err)
	}
}

// An older file whose halfway key is F16 keeps it; tracking moves along.
func TestTrackingKeyMovedOffClash(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"normalKey":"F13","closeUpKey":"F14","halfwayKey":"F16"}`))
	if loaded.HalfwayKey != "F16" || loaded.TrackingKey != "F15" || len(problems) != 1 {
		t.Fatalf("%+v %q", loaded, problems)
	}
	if err := loaded.Bindings().Validate(); err != nil {
		t.Fatal(err)
	}
	loaded, problems, _ = Load(write(t, `{"version":1,"trackingKey":"midi cc 1/40"}`))
	if loaded.TrackingKey != "MIDI CC 1/40" || len(problems) != 0 {
		t.Fatalf("%+v %q", loaded, problems)
	}
}

func TestUnreadableFileSetAside(t *testing.T) {
	path := write(t, `not json`)
	loaded, problems, err := Load(path)
	if err != nil || loaded.NormalKey != "F13" || len(problems) == 0 {
		t.Fatal(err, loaded, problems)
	}
	if _, err := os.Stat(path + ".invalid"); err != nil {
		t.Fatal("not set aside")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("original still present")
	}
}

func TestWrongVersionSetAside(t *testing.T) {
	path := write(t, `{"version":2}`)
	if _, problems, _ := Load(path); len(problems) == 0 {
		t.Fatal("no problem reported")
	}
}

func TestHalfwayZoomValidation(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"halfwayZoom":99}`))
	if loaded.HalfwayZoom != 0 || len(problems) != 1 || !strings.Contains(problems[0], "halfwayZoom") {
		t.Fatalf("%v %q", loaded.HalfwayZoom, problems)
	}
	loaded, problems, _ = Load(write(t, `{"version":1,"halfwayZoom":2.5}`))
	if loaded.HalfwayZoom != 2.5 || len(problems) != 0 {
		t.Fatalf("%v %q", loaded.HalfwayZoom, problems)
	}
}

func TestCameraZoomBadEntryDropped(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"cameraZoom":{"good":{"halfway":2},"bad":{"halfway":0.5},"worse":{"closeUp":40}}}`))
	if _, ok := loaded.CameraZoom["good"]; !ok || len(loaded.CameraZoom) != 1 || len(problems) != 2 {
		t.Fatalf("%+v %q", loaded.CameraZoom, problems)
	}
	loaded, problems, _ = Load(write(t, `{"version":1,"cameraZoom":[1,2]}`))
	if len(loaded.CameraZoom) != 0 || len(problems) != 1 {
		t.Fatalf("%+v %q", loaded.CameraZoom, problems)
	}
}

func TestFreeKeyFallsBackWhenEverythingIsTaken(t *testing.T) {
	var all []string
	for n := 13; n <= 24; n++ {
		all = append(all, "F"+strconv.Itoa(n))
	}
	if got := freeKey(all...); got != "F15" {
		t.Fatalf("got %s", got)
	}
	if got := freeKey("F15", "F16"); got != "F17" {
		t.Fatalf("got %s", got)
	}
}

func TestCloneIsIndependent(t *testing.T) {
	original := Defaults()
	original.CameraZoom["x"] = ZoomOverride{CloseUp: 2}
	clone := original.Clone()
	clone.CameraZoom["x"] = ZoomOverride{CloseUp: 3}
	clone.CameraZoom["y"] = ZoomOverride{}
	if original.CameraZoom["x"].CloseUp != 2 || len(original.CameraZoom) != 1 {
		t.Fatal("clone shares the override map")
	}
}

func TestBindingsRoundTrip(t *testing.T) {
	loaded := Defaults().WithBindings(hotkey.Bindings{Normal: "A", Halfway: "B", CloseUp: "C"})
	if bindings := loaded.Bindings(); bindings.Normal != "A" || bindings.Halfway != "B" || bindings.CloseUp != "C" {
		t.Fatalf("%+v", bindings)
	}
}

func TestSaveFailureLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.Mkdir(path, 0o700); err != nil { // a directory where the file should go
		t.Fatal(err)
	}
	if err := Save(path, Defaults()); err == nil {
		t.Fatal("save over a directory succeeded")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestFileStoreAndDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := FileStore(path).Save(Defaults()); err != nil {
		t.Fatal(err)
	}
	if _, problems, err := Load(path); err != nil || len(problems) != 0 {
		t.Fatal(err, problems)
	}
	folder, err := Dir()
	if err != nil || filepath.Base(folder) != "Punchline" {
		t.Fatalf("%q %v", folder, err)
	}
}

func TestMIDIBindingsRoundTrip(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"closeUpKey":"midi cc 1/32","halfwayKey":"MIDI Note 10/36"}`))
	if loaded.CloseUpKey != "MIDI CC 1/32" || loaded.HalfwayKey != "MIDI Note 10/36" || loaded.NormalKey != "F13" || len(problems) != 0 {
		t.Fatalf("%+v %q", loaded, problems)
	}
	_, problems, _ = Load(write(t, `{"version":1,"closeUpKey":"midi cc 99/1"}`))
	if len(problems) != 1 {
		t.Fatalf("bad MIDI accepted: %q", problems)
	}
}

// The newest binding gives way: an older file using F17 for tracking keeps
// it, and gestures moves to the next free F-key.
func TestGesturesKeyMovedOffClash(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"trackingKey":"F17"}`))
	if loaded.TrackingKey != "F17" || loaded.GesturesKey != "F16" || len(problems) != 1 {
		t.Fatalf("%+v %q", loaded, problems)
	}
	if err := loaded.Bindings().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTextAfterTheSettingsSetsTheFileAside(t *testing.T) {
	path := write(t, `{"version":1,"normalKey":"F18"} leftover`)
	loaded, problems, _ := Load(path)
	if loaded.NormalKey != "F13" || len(problems) == 0 {
		t.Fatalf("normalKey %s, problems %q", loaded.NormalKey, problems)
	}
	if _, err := os.Stat(path + ".invalid"); err != nil {
		t.Fatal("not set aside")
	}
}

// One bad value loses only itself, not the camera's other overrides, and not
// other cameras (DCU-032).
func TestCameraZoomKeepsTheValidValues(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"cameraZoom":{
		"one":{"halfway":2.5,"closeUp":99},"two":{"closeUp":"big","normal":1.5},"three":{"closeUp":3,"sideways":2},"four":7}}`))
	want := map[string]ZoomOverride{"one": {Halfway: 2.5}, "two": {Normal: 1.5}, "three": {CloseUp: 3}}
	if !reflect.DeepEqual(loaded.CameraZoom, want) {
		t.Errorf("got %+v; want %+v", loaded.CameraZoom, want)
	}
	if len(problems) != 4 {
		t.Errorf("%d problems; want 4: %q", len(problems), problems)
	}
}

// Equal normal and close-up keys go back to their defaults. Other bindings stay.
func TestEqualKeysLeaveOtherBindingsAlone(t *testing.T) {
	loaded, problems, _ := Load(write(t, `{"version":1,"normalKey":"F18","closeUpKey":"F18","halfwayKey":"A","trackingKey":"B","gesturesKey":"MIDI CC 1/40"}`))
	want := hotkey.Bindings{Normal: "F13", CloseUp: "F14", Halfway: "A", Tracking: "B", Gestures: "MIDI CC 1/40"}
	if loaded.Bindings() != want || len(problems) != 1 {
		t.Errorf("got %+v, problems %q", loaded.Bindings(), problems)
	}
}
