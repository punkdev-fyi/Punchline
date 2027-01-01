package icon

import "testing"

// The colours DCU-028 gives, written out so that a new release of the theme
// cannot change the icon unnoticed.
func TestIconColoursMatchTheSpecification(t *testing.T) {
	const size = 36 // the menu bar's 18 points on a Retina display
	for style, expected := range map[Style]struct{ outline, glyph [3]byte }{
		Active:   {[3]byte{0xf5, 0x9e, 0xf3}, [3]byte{0xf8, 0x94, 0xf8}},
		Inactive: {[3]byte{0x67, 0x47, 0x6d}, [3]byte{0x68, 0x43, 0x6f}},
	} {
		content := Render(size, style)
		for place, example := range map[string]struct {
			column, row int
			colour      [3]byte
		}{
			"outline": {size / 2, 1, expected.outline},
			"handle":  {24, 24, expected.glyph},
			"lens":    {16, 16, [3]byte{0x12, 0x13, 0x1c}},
		} {
			blue, green, red, alpha := pixels(content, size, example.column, example.row)
			if got := [3]byte{red, green, blue}; got != example.colour || alpha != 255 {
				t.Errorf("style %d %s: got %x alpha %d, want %x", style, place, got, alpha, example.colour)
			}
		}
	}
}
