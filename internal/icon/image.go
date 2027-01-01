package icon

import "image"

// Image returns the icon as an image (straight alpha), for writing files.
func Image(size int, style Style) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, size, size))
	content := Render(size, style)
	for i := 0; i+3 < len(content); i += 4 {
		// Render is B, G, R, A; NRGBA is R, G, B, A.
		picture.Pix[i], picture.Pix[i+1], picture.Pix[i+2], picture.Pix[i+3] = content[i+2], content[i+1], content[i], content[i+3]
	}
	return picture
}

// App icon geometry from Apple's macOS icon grid: on a 1024 canvas the
// rounded tile is 824 wide, leaving a 100 px transparent margin, so the icon
// sits at the same size as other apps' icons in Finder and the Dock.
const (
	appCanvas = 1024
	appTile   = 824
)

// AppIcon returns the application icon at size×size: the armed (pink)
// menu bar icon, inset within the standard transparent margin.
func AppIcon(size int) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, size, size))
	tile := size * appTile / appCanvas
	if tile < 1 {
		return picture
	}
	off := (size - tile) / 2
	artwork := Image(tile, Active)
	for y := 0; y < tile; y++ {
		for x := 0; x < tile; x++ {
			picture.SetNRGBA(off+x, off+y, artwork.NRGBAAt(x, y))
		}
	}
	return picture
}
