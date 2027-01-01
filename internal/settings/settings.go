// Package settings holds the persisted configuration: defaults, validation,
// load and atomic save. It has no OS-specific code.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/product"
)

// Version is the only settings format understood.
const Version = 1

// MaxMagnification bounds configured zoom levels.
const MaxMagnification = 16.0

const maxFileSize = 64 << 10

// FileName is the settings file's name within Dir.
const FileName = "settings.json"

// ZoomOverride replaces the global zoom levels for one camera. Zero means
// "use the global value".
type ZoomOverride struct {
	Normal  float64 `json:"normal,omitempty"`
	Halfway float64 `json:"halfway,omitempty"`
	CloseUp float64 `json:"closeUp,omitempty"`
}

// Settings is the persisted configuration.
type Settings struct {
	Version         int    `json:"version"`
	HotkeysEnabled  bool   `json:"hotkeysEnabled"`
	NormalKey       string `json:"normalKey"`
	HalfwayKey      string `json:"halfwayKey"`
	CloseUpKey      string `json:"closeUpKey"`
	TrackingKey     string `json:"trackingKey"`
	GesturesKey     string `json:"gesturesKey"`
	PreferredCamera string `json:"preferredCamera"`
	// NormalZoom is the normal framing magnification.
	NormalZoom float64 `json:"normalZoom"`
	// HalfwayZoom is the halfway magnification; 0 means the camera model's
	// halfway level. Cameras without one never use the halfway hotkey.
	HalfwayZoom float64 `json:"halfwayZoom"`
	// CloseUpZoom is the close-up magnification; 0 means the camera maximum.
	CloseUpZoom float64 `json:"closeUpZoom"`
	// CameraZoom holds per-camera overrides keyed by camera ID.
	CameraZoom map[string]ZoomOverride `json:"cameraZoom"`
}

// Defaults returns the configuration used without a settings file.
func Defaults() Settings {
	bindings := hotkey.DefaultBindings()
	return Settings{
		Version:        Version,
		HotkeysEnabled: true,
		NormalKey:      string(bindings.Normal),
		HalfwayKey:     string(bindings.Halfway),
		CloseUpKey:     string(bindings.CloseUp),
		TrackingKey:    string(bindings.Tracking),
		GesturesKey:    string(bindings.Gestures),
		NormalZoom:     1,
		CloseUpZoom:    0,
		CameraZoom:     map[string]ZoomOverride{},
	}
}

// Bindings returns the hotkey bindings.
func (current Settings) Bindings() hotkey.Bindings {
	return hotkey.Bindings{Normal: hotkey.Key(current.NormalKey), Halfway: hotkey.Key(current.HalfwayKey),
		CloseUp: hotkey.Key(current.CloseUpKey), Tracking: hotkey.Key(current.TrackingKey), Gestures: hotkey.Key(current.GesturesKey)}
}

// WithBindings returns a copy with the given bindings.
func (current Settings) WithBindings(bindings hotkey.Bindings) Settings {
	current.NormalKey, current.HalfwayKey, current.CloseUpKey = string(bindings.Normal), string(bindings.Halfway), string(bindings.CloseUp)
	current.TrackingKey, current.GesturesKey = string(bindings.Tracking), string(bindings.Gestures)
	return current
}

// Clone returns a deep copy.
func (current Settings) Clone() Settings {
	overrides := make(map[string]ZoomOverride, len(current.CameraZoom))
	for id, override := range current.CameraZoom {
		overrides[id] = override
	}
	current.CameraZoom = overrides
	return current
}

// Dir returns the platform-appropriate per-user folder for settings and log:
// %LOCALAPPDATA%\Punchline on Windows, ~/Library/Application Support/Punchline
// on macOS.
func Dir() (string, error) {
	var base string
	var err error
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			base, err = os.UserCacheDir()
		}
	} else {
		base, err = os.UserConfigDir()
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(base, product.ShortName), nil
}

// readBounded reads at most one byte more than a settings file may hold, which
// is enough to tell that it is too large.
func readBounded(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxFileSize+1))
}

// Load reads path. A missing file yields defaults. Invalid fields are
// replaced by their defaults and reported in problems (by field and reason,
// never content). A file that cannot be understood at all is renamed to
// path+".invalid" so a later save does not destroy it.
func Load(path string) (loaded Settings, problems []string, err error) {
	loaded = Defaults()
	content, err := readBounded(path)
	if errors.Is(err, os.ErrNotExist) {
		return loaded, nil, nil
	}
	if err != nil {
		return loaded, nil, err
	}
	quarantine := func(reason string) (Settings, []string, error) {
		problems = append(problems, "file ignored: "+reason)
		if renameError := os.Rename(path, path+".invalid"); renameError != nil {
			problems = append(problems, "could not set invalid file aside: "+renameError.Error())
		} else {
			problems = append(problems, "invalid file kept as "+filepath.Base(path)+".invalid")
		}
		return Defaults(), problems, nil
	}
	if len(content) > maxFileSize {
		return quarantine("larger than 64 KiB")
	}
	var fields map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(content))
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		return quarantine("not a JSON object")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return quarantine("text after the settings")
	}
	var version int
	if raw, ok := fields["version"]; !ok || json.Unmarshal(raw, &version) != nil || version != Version {
		return quarantine(fmt.Sprintf("version is not %d", Version))
	}

	bad := func(field, reason string) { problems = append(problems, field+": "+reason+"; using default") }
	known := map[string]func(json.RawMessage){
		"version": func(json.RawMessage) {},
		"hotkeysEnabled": func(content json.RawMessage) {
			if json.Unmarshal(content, &loaded.HotkeysEnabled) != nil {
				loaded.HotkeysEnabled = Defaults().HotkeysEnabled
				bad("hotkeysEnabled", "not a boolean")
			}
		},
		"normalKey":   keyField(&loaded.NormalKey, "normalKey", bad),
		"halfwayKey":  keyField(&loaded.HalfwayKey, "halfwayKey", bad),
		"closeUpKey":  keyField(&loaded.CloseUpKey, "closeUpKey", bad),
		"trackingKey": keyField(&loaded.TrackingKey, "trackingKey", bad),
		"gesturesKey": keyField(&loaded.GesturesKey, "gesturesKey", bad),
		"preferredCamera": func(content json.RawMessage) {
			var text string
			if json.Unmarshal(content, &text) != nil || len(text) > 512 {
				bad("preferredCamera", "not a string")
				return
			}
			loaded.PreferredCamera = text
		},
		"normalZoom": func(content json.RawMessage) {
			var value float64
			if json.Unmarshal(content, &value) != nil || !validMagnification(value, false) {
				bad("normalZoom", fmt.Sprintf("must be between 1 and %g", MaxMagnification))
				return
			}
			loaded.NormalZoom = value
		},
		"halfwayZoom": func(content json.RawMessage) {
			var value float64
			if json.Unmarshal(content, &value) != nil || !validMagnification(value, true) {
				bad("halfwayZoom", fmt.Sprintf("must be 0 (camera's halfway level) or between 1 and %g", MaxMagnification))
				return
			}
			loaded.HalfwayZoom = value
		},
		"closeUpZoom": func(content json.RawMessage) {
			var value float64
			if json.Unmarshal(content, &value) != nil || !validMagnification(value, true) {
				bad("closeUpZoom", fmt.Sprintf("must be 0 (camera maximum) or between 1 and %g", MaxMagnification))
				return
			}
			loaded.CloseUpZoom = value
		},
		"cameraZoom": func(content json.RawMessage) {
			var entries map[string]json.RawMessage
			if json.Unmarshal(content, &entries) != nil {
				bad("cameraZoom", "not an object of cameras")
				return
			}
			for id, entry := range entries {
				override, entryProblems := loadOverride(entry)
				problems = append(problems, entryProblems...)
				if override != (ZoomOverride{}) {
					loaded.CameraZoom[id] = override
				}
			}
		},
	}
	names := make([]string, 0, len(fields))
	for fieldName := range fields {
		names = append(names, fieldName)
	}
	sort.Strings(names)
	for _, fieldName := range names {
		if action, ok := known[fieldName]; ok {
			action(fields[fieldName])
		} else {
			problems = append(problems, fmt.Sprintf("unknown field %q ignored", fieldName))
		}
	}
	if loaded.CameraZoom == nil {
		loaded.CameraZoom = map[string]ZoomOverride{}
	}
	if loaded.NormalKey == loaded.CloseUpKey {
		problems = append(problems, "normalKey and closeUpKey are the same; using their defaults")
		defaults := Defaults()
		loaded.NormalKey, loaded.CloseUpKey = defaults.NormalKey, defaults.CloseUpKey
	}
	// Bindings added later (halfway, tracking, gestures, in that order) give
	// way on a clash, typically in a file from before they existed whose
	// keys already use their defaults: keep the older bindings, move the
	// newer one to a free key.
	used := []string{loaded.NormalKey, loaded.CloseUpKey}
	for _, binding := range []struct {
		name string
		key  *string
	}{{"halfwayKey", &loaded.HalfwayKey}, {"trackingKey", &loaded.TrackingKey}, {"gesturesKey", &loaded.GesturesKey}} {
		for _, taken := range used {
			if *binding.key == taken {
				problems = append(problems, binding.name+" clashes with another binding; using a free F-key")
				*binding.key = freeKey(used...)
				break
			}
		}
		used = append(used, *binding.key)
	}
	return loaded, problems, nil
}

// loadOverride reads one camera's zoom levels. A bad value loses only itself.
func loadOverride(entry json.RawMessage) (override ZoomOverride, problems []string) {
	var values map[string]json.RawMessage
	if json.Unmarshal(entry, &values) != nil {
		return override, []string{"cameraZoom: an entry is not an object of {normal, halfway, closeUp}; ignored"}
	}
	levels := map[string]*float64{"normal": &override.Normal, "halfway": &override.Halfway, "closeUp": &override.CloseUp}
	for name, value := range values {
		level, known := levels[name]
		if !known {
			problems = append(problems, fmt.Sprintf("cameraZoom: unknown field %q ignored", name))
			continue
		}
		var magnification float64
		if json.Unmarshal(value, &magnification) != nil || !validMagnification(magnification, true) {
			problems = append(problems, fmt.Sprintf("cameraZoom: %s must be 0 or between 1 and %g; using the general setting", name, MaxMagnification))
			continue
		}
		*level = magnification
	}
	sort.Strings(problems)
	return override, problems
}

// freeKey returns the first of F15..F24, then F13..F14, not in used.
func freeKey(used ...string) string {
	for _, number := range []int{15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 13, 14} {
		candidate := fmt.Sprintf("F%d", number)
		clash := false
		for _, taken := range used {
			clash = clash || taken == candidate
		}
		if !clash {
			return candidate
		}
	}
	return Defaults().HalfwayKey
}

func keyField(destination *string, name string, bad func(string, string)) func(json.RawMessage) {
	return func(value json.RawMessage) {
		var text string
		if json.Unmarshal(value, &text) != nil {
			bad(name, "not a string")
			return
		}
		key, ok := hotkey.Parse(text)
		if !ok {
			bad(name, "not a supported key")
			return
		}
		*destination = string(key)
	}
}

func validMagnification(value float64, zeroOK bool) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	if value == 0 {
		return zeroOK
	}
	return value >= 1 && value <= MaxMagnification
}

// Save writes the settings to path atomically.
func Save(path string, current Settings) error {
	current.Version = Version
	if current.CameraZoom == nil {
		current.CameraZoom = map[string]ZoomOverride{}
	}
	content, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	content = append(content, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), "settings-*.tmp")
	if err != nil {
		return err
	}
	_, writeError := temporary.Write(content)
	closeError := temporary.Close()
	if writeError == nil {
		writeError = closeError
	}
	if writeError != nil {
		os.Remove(temporary.Name())
		return writeError
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		os.Remove(temporary.Name())
		return err
	}
	return nil
}

// FileStore saves settings to a fixed path.
type FileStore string

// Save writes the settings to the store's path.
func (store FileStore) Save(current Settings) error { return Save(string(store), current) }
