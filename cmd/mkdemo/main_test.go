package main

import (
	"bytes"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
)

// The joke needs its order: normal, the key, the close-up at once, the other key,
// and normal again, so that it loops.
func TestStoryIsNormalThenCloseUpThenNormal(t *testing.T) {
	story := storyboard()
	if story[0].zoom != 1 || story[len(story)-1].zoom != 1 {
		t.Fatalf("starts at %g and ends at %g, want 1 and 1", story[0].zoom, story[len(story)-1].zoom)
	}
	var changes []float64
	for i := 1; i < len(story); i++ {
		if story[i].zoom == story[i-1].zoom {
			continue
		}
		changes = append(changes, story[i].zoom)
		if story[i].zoom == 4 && !story[i-1].closeUpPressed {
			t.Errorf("frame %d: the close-up came without its key", i)
		}
		if story[i].zoom == 1 && !story[i-1].normalPressed {
			t.Errorf("frame %d: normal came without its key", i)
		}
	}
	if len(changes) != 2 || changes[0] != 4 || changes[1] != 1 {
		t.Errorf("the zoom went to %v, want one jump to 4 and one back to 1", changes)
	}
}

// The limits for a README picture: under 15 seconds and 3 MB, and no wider than GitHub shows.
func TestDemonstrationInTheReadme(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "images", "punchline-demo.gif"))
	if err != nil {
		t.Fatal(err)
	}
	if len(content) > 3_000_000 {
		t.Errorf("%d bytes, over 3 MB", len(content))
	}
	animation, err := gif.DecodeAll(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	if animation.Config.Width != canvasWidth || animation.Config.Height != canvasHeight || canvasWidth > 830 {
		t.Errorf("size %dx%d, want %dx%d", animation.Config.Width, animation.Config.Height, canvasWidth, canvasHeight)
	}
	story, hundredths := storyboard(), 0
	if len(animation.Delay) != len(story) {
		t.Fatalf("%d frames, but the story has %d: run scripts/record-demo.sh", len(animation.Delay), len(story))
	}
	for i, delay := range animation.Delay {
		hundredths += delay
		if delay != story[i].hundredths {
			t.Errorf("frame %d lasts %d, want %d: run scripts/record-demo.sh", i, delay, story[i].hundredths)
		}
	}
	if hundredths >= 1500 {
		t.Errorf("%d hundredths of a second, want under 15 seconds", hundredths)
	}
	if animation.LoopCount != 0 {
		t.Errorf("loop count %d, want 0, which repeats forever", animation.LoopCount)
	}
}
