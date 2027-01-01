package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteIconset(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "AppIcon.iconset")
	if err := write(dir); err != nil {
		t.Fatal(err)
	}
	for _, image := range iconset {
		file, err := os.Open(filepath.Join(dir, image.name))
		if err != nil {
			t.Fatal(err)
		}
		imageConfig, err := png.DecodeConfig(file)
		file.Close()
		if err != nil || imageConfig.Width != image.pixels || imageConfig.Height != image.pixels {
			t.Errorf("%s: %v %dx%d", image.name, err, imageConfig.Width, imageConfig.Height)
		}
	}
}
