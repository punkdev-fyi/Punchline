// Package icon draws the tray / menu bar icon into a pixel buffer: a
// magnifying glass on a dark rounded tile with a neon outline, in Thyme's
// palette. Pink when armed, muted when idle. Pure Go; the desktop package
// turns the buffer into a native icon.
package icon

import (
	"math"

	"github.com/punkdev-fyi/thyme-theme"
)

// Style selects the icon's colours.
type Style int

const (
	Active   Style = iota // hotkeys enabled and camera connected
	Inactive              // disabled, or no camera
)

type linearColour struct{ red, green, blue float64 }

func hex(rawValue uint32) linearColour {
	return linearColour{float64(rawValue>>16&0xff) / 255, float64(rawValue>>8&0xff) / 255, float64(rawValue&0xff) / 255}
}

var (
	panelFill = hex(thyme.PanelFill)
	palette   = map[Style][2]linearColour{
		//        outline          glyph
		Active:   {hex(thyme.OutlineColour), hex(thyme.PrimaryText)},
		Inactive: {hex(thyme.MutedOutlineColour), hex(thyme.MutedPrimaryText)},
	}
)

// Render returns size*size pixels, top-down rows, 4 bytes per pixel in
// B, G, R, A order with straight (non-premultiplied) alpha.
func Render(size int, style Style) []byte {
	pixels := make([]byte, size*size*4)
	if size <= 0 {
		return pixels
	}
	colours, ok := palette[style]
	if !ok {
		colours = palette[Inactive]
	}
	side := float64(size)
	half := side/2 - 0.5
	corner := 0.22 * side
	outline := math.Max(1, side/16)

	centreX, centreY := 0.44*side, 0.44*side
	radius := 0.19 * side
	ring := math.Max(1.3, 0.08*side)
	grip := math.Max(1.7, 0.11*side)
	// The handle starts half its width outside the ring's centre line, so its
	// rounded end reaches the ring but never crosses into the lens.
	handleStart := radius + grip/2
	gripStartX, gripStartY := centreX+handleStart*0.7071, centreY+handleStart*0.7071
	gripEndX, gripEndY := 0.73*side, 0.73*side

	const samples = 4
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var redSum, greenSum, blueSum, alphaSum float64
			for sampleY := 0; sampleY < samples; sampleY++ {
				for sampleX := 0; sampleX < samples; sampleX++ {
					pointX := float64(x) + (float64(sampleX)+0.5)/samples
					pointY := float64(y) + (float64(sampleY)+0.5)/samples
					tileDistance := roundRect(pointX-side/2, pointY-side/2, half, corner)
					if tileDistance > 0 {
						continue
					}
					colour := panelFill
					if tileDistance > -outline {
						colour = colours[0]
					}
					glyphDistance := math.Min(
						math.Abs(math.Hypot(pointX-centreX, pointY-centreY)-radius)-ring/2,
						distanceToSegment(pointX, pointY, gripStartX, gripStartY, gripEndX, gripEndY)-grip/2)
					if glyphDistance <= 0 {
						colour = colours[1]
					}
					redSum += colour.red
					greenSum += colour.green
					blueSum += colour.blue
					alphaSum++
				}
			}
			offset := (y*size + x) * 4
			if alphaSum > 0 {
				pixels[offset+0] = byte(math.Round(blueSum / alphaSum * 255))
				pixels[offset+1] = byte(math.Round(greenSum / alphaSum * 255))
				pixels[offset+2] = byte(math.Round(redSum / alphaSum * 255))
			}
			pixels[offset+3] = byte(math.Round(alphaSum / (samples * samples) * 255))
		}
	}
	return pixels
}

// roundRect is the signed distance from a point, relative to the centre, to a
// square of halfSize with corners of the given radius.
func roundRect(pointX, pointY, halfSize, radius float64) float64 {
	distanceX, distanceY := math.Abs(pointX)-(halfSize-radius), math.Abs(pointY)-(halfSize-radius)
	return math.Hypot(math.Max(distanceX, 0), math.Max(distanceY, 0)) + math.Min(math.Max(distanceX, distanceY), 0) - radius
}

func distanceToSegment(pointX, pointY, startX, startY, endX, endY float64) float64 {
	deltaX, deltaY := endX-startX, endY-startY
	along := ((pointX-startX)*deltaX + (pointY-startY)*deltaY) / (deltaX*deltaX + deltaY*deltaY)
	along = math.Max(0, math.Min(1, along))
	return math.Hypot(pointX-(startX+along*deltaX), pointY-(startY+along*deltaY))
}
