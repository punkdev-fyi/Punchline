package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The settings file is edited by hand. Whatever it holds, loading must give
// settings that save and load again unchanged and without complaint.
func FuzzLoad(f *testing.F) {
	f.Add([]byte(`{"version":1,"normalKey":"F13","cameraZoom":{"a":{"normal":1.5}}}`))
	f.Add([]byte(`{"version":1,"normalKey":"F14","closeUpKey":"midi:cc:1:32","closeUpZoom":99,"other":null}`))
	f.Add([]byte(`{"version":2}`))
	f.Fuzz(func(t *testing.T, content []byte) {
		path := filepath.Join(t.TempDir(), FileName)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, _, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := Save(path, loaded); err != nil {
			t.Fatalf("loaded settings cannot be saved: %v", err)
		}
		again, problems, err := Load(path)
		if err != nil || len(problems) != 0 {
			t.Fatalf("saved settings are refused: %v, %v", problems, err)
		}
		if !reflect.DeepEqual(loaded, again) {
			t.Fatalf("changed by saving:\n%+v\n%+v", loaded, again)
		}
	})
}
