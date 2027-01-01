package icon

import (
	"image/color"
	"math"
	"testing"
)

func transparent(pixel color.NRGBA) bool { return pixel.A == 0 }

func pixels(content []byte, size, column, row int) (blue, green, red, alpha byte) {
	offset := (row*size + column) * 4
	return content[offset], content[offset+1], content[offset+2], content[offset+3]
}

func TestRender(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32, 64} {
		content := Render(size, Active)
		if len(content) != size*size*4 {
			t.Fatalf("len %d", len(content))
		}
		if _, _, _, alpha := pixels(content, size, 0, 0); alpha != 0 {
			t.Errorf("%d: rounded corner not transparent", size)
		}
		// Inside the lens: the dark panel shows through, fully opaque.
		if blue, green, red, alpha := pixels(content, size, size*44/100, size*44/100); alpha != 255 || red > 0x30 || green > 0x30 || blue > 0x40 {
			t.Errorf("%d: lens centre not dark panel: %d %d %d %d", size, red, green, blue, alpha)
		}
		// Edge midpoint: the pink outline.
		if _, green, red, alpha := pixels(content, size, size/2, 0); alpha == 0 || red < 0x80 || green > red {
			t.Errorf("%d: outline missing at top edge", size)
		}
	}
}

func TestStylesDistinct(t *testing.T) {
	const size = 32
	// A pixel on the handle.
	_, greenArmed, redArmed, _ := pixels(Render(size, Active), size, 21, 21)
	_, _, redIdle, _ := pixels(Render(size, Inactive), size, 21, 21)
	if redArmed < 0xe0 || greenArmed > 0xa0 {
		t.Errorf("active glyph not pink: r %x g %x", redArmed, greenArmed)
	}
	if redIdle > 0x90 {
		t.Errorf("inactive glyph not muted: r %x", redIdle)
	}
}

func TestImageMatchesRender(t *testing.T) {
	const size = 32
	picture, content := Image(size, Active), Render(size, Active)
	for _, point := range [][2]int{{0, 0}, {16, 0}, {14, 14}, {21, 21}} {
		blue, green, red, alpha := pixels(content, size, point[0], point[1])
		pixel := picture.NRGBAAt(point[0], point[1])
		if pixel.R != red || pixel.G != green || pixel.B != blue || pixel.A != alpha {
			t.Errorf("%v: image %v, render %d %d %d %d", point, pixel, red, green, blue, alpha)
		}
	}
}

func TestAppIconInsetInMargin(t *testing.T) {
	for _, size := range []int{16, 32, 128, 512, 1024} {
		picture := AppIcon(size)
		if picture.Bounds().Dx() != size || picture.Bounds().Dy() != size {
			t.Fatalf("%d: bounds %v", size, picture.Bounds())
		}
		margin := size * (appCanvas - appTile) / 2 / appCanvas
		if margin > 0 && !transparent(picture.NRGBAAt(margin-1, size/2)) {
			t.Errorf("%d: margin not transparent", size)
		}
		// The tile's top edge midpoint carries the pink outline.
		if pixel := picture.NRGBAAt(size/2, margin+1); pixel.A == 0 || pixel.R < 0x80 {
			t.Errorf("%d: outline missing at tile top: %v", size, pixel)
		}
		// The lens centre is the opaque dark panel.
		if pixel := picture.NRGBAAt(margin+(size-2*margin)*44/100, margin+(size-2*margin)*44/100); pixel.A != 255 || pixel.R > 0x30 {
			t.Errorf("%d: lens centre %v", size, pixel)
		}
	}
	if AppIcon(1).Bounds().Dx() != 1 {
		t.Error("tiny size")
	}
}

// Nothing of the glyph may fall inside the lens: every pixel whose square
// lies wholly within the ring's inner edge must be the plain dark panel.
func TestLensInteriorClear(t *testing.T) {
	for _, size := range []int{16, 18, 32, 36, 64, 256, 1024} {
		side := float64(size)
		centreX, centreY := 0.44*side, 0.44*side
		ring := math.Max(1.3, 0.08*side)
		inner := 0.19*side - ring/2
		content := Render(size, Active)
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				// Farthest corner of the pixel from the lens centre.
				deltaX := math.Max(math.Abs(float64(x)-centreX), math.Abs(float64(x+1)-centreX))
				deltaY := math.Max(math.Abs(float64(y)-centreY), math.Abs(float64(y+1)-centreY))
				if math.Hypot(deltaX, deltaY) >= inner {
					continue
				}
				if blue, green, red, alpha := pixels(content, size, x, y); alpha != 255 || red != 0x12 || green != 0x13 || blue != 0x1c {
					t.Fatalf("%d: glyph inside the lens at (%d,%d): %02x%02x%02x a%d", size, x, y, red, green, blue, alpha)
				}
			}
		}
	}
}
