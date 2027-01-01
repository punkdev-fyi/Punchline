package main

import (
	"image"
	"math"
)

type colour struct{ red, green, blue float64 }

func hex(value int) colour {
	return colour{float64(value >> 16 & 0xff), float64(value >> 8 & 0xff), float64(value & 0xff)}
}

type point struct{ across, down float64 }

// shape gives the signed distance from a point to its edge, negative inside.
type shape func(across, down float64) float64

func ellipse(centreX, centreY, radiusX, radiusY float64) shape {
	return func(across, down float64) float64 {
		across, down = across-centreX, down-centreY
		scaled := math.Hypot(across/radiusX, down/radiusY)
		if scaled == 0 {
			return -min(radiusX, radiusY)
		}
		return scaled * (scaled - 1) / math.Hypot(across/(radiusX*radiusX), down/(radiusY*radiusY))
	}
}

func circle(centreX, centreY, radius float64) shape {
	return ellipse(centreX, centreY, radius, radius)
}

// box is a rectangle with rounded corners, from its left and top.
func box(left, top, width, height, corner float64) shape {
	return func(across, down float64) float64 {
		distanceX := math.Abs(across-left-width/2) - width/2 + corner
		distanceY := math.Abs(down-top-height/2) - height/2 + corner
		return math.Hypot(max(distanceX, 0), max(distanceY, 0)) + min(max(distanceX, distanceY), 0) - corner
	}
}

// line joins points with a rounded stroke.
func line(width float64, points ...point) shape {
	return func(across, down float64) float64 {
		nearest := math.Inf(1)
		for i := 1; i < len(points); i++ {
			from, to := points[i-1], points[i]
			deltaX, deltaY := to.across-from.across, to.down-from.down
			along := ((across-from.across)*deltaX + (down-from.down)*deltaY) / (deltaX*deltaX + deltaY*deltaY)
			along = max(0, min(1, along))
			nearest = min(nearest, math.Hypot(across-from.across-along*deltaX, down-from.down-along*deltaY))
		}
		return nearest - width/2
	}
}

// curve is a smooth stroke from one point to another, pulled towards a third.
func curve(width float64, from, pull, to point) shape {
	const steps = 16
	points := make([]point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		along := float64(i) / steps
		before, after := (1-along)*(1-along), along*along
		middle := 2 * along * (1 - along)
		points = append(points, point{before*from.across + middle*pull.across + after*to.across, before*from.down + middle*pull.down + after*to.down})
	}
	return line(width, points...)
}

func outline(inside shape, width float64) shape {
	return func(across, down float64) float64 { return math.Abs(inside(across, down)) - width/2 }
}

func both(first, second shape) shape {
	return func(across, down float64) float64 { return max(first(across, down), second(across, down)) }
}

// above is everything higher than a level.
func above(level float64) shape { return func(_, down float64) float64 { return down - level } }

// painter draws shapes onto a picture. Its own coordinates are scaled and moved
// to the picture's, and a clip keeps them inside a shape of the picture.
type painter struct {
	picture          *image.RGBA
	scale            float64
	originX, originY float64
	clip             shape
}

func (brush painter) fill(filled shape, paint colour) {
	bounds := brush.picture.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pictureX, pictureY := float64(x)+0.5, float64(y)+0.5
			cover := 0.5 - filled((pictureX-brush.originX)/brush.scale, (pictureY-brush.originY)/brush.scale)*brush.scale
			if cover <= 0 {
				continue
			}
			if brush.clip != nil {
				cover = min(cover, 0.5-brush.clip(pictureX, pictureY))
			}
			if cover = min(cover, 1); cover <= 0 {
				continue
			}
			pixel := brush.picture.Pix[brush.picture.PixOffset(x, y):]
			for i, channel := range [3]float64{paint.red, paint.green, paint.blue} {
				pixel[i] = byte(math.Round(float64(pixel[i])*(1-cover) + channel*cover))
			}
			pixel[3] = 255
		}
	}
}

// letters holds the few characters the picture needs, as strokes in a box one
// unit high.
var letters = map[rune][][]point{
	'F': {{{0.55, 0}, {0, 0}, {0, 1}}, {{0, 0.48}, {0.45, 0.48}}},
	'1': {{{0.08, 0.2}, {0.32, 0}, {0.32, 1}}},
	'3': {{{0.02, 0.13}, {0.18, 0}, {0.38, 0}, {0.53, 0.13}, {0.53, 0.33}, {0.38, 0.47}, {0.2, 0.47}}, {{0.38, 0.47}, {0.56, 0.62}, {0.56, 0.85}, {0.4, 1}, {0.17, 1}, {0, 0.86}}},
	'4': {{{0.44, 1}, {0.44, 0}, {0, 0.68}, {0.6, 0.68}}},
	'×': {{{0.06, 0.42}, {0.5, 0.9}}, {{0.5, 0.42}, {0.06, 0.9}}},
	'Y': {{{0, 0}, {0.28, 0.5}, {0.56, 0}}, {{0.28, 0.5}, {0.28, 1}}},
	'O': {{{0.18, 0}, {0.4, 0}, {0.58, 0.2}, {0.58, 0.8}, {0.4, 1}, {0.18, 1}, {0, 0.8}, {0, 0.2}, {0.18, 0}}},
	'U': {{{0, 0}, {0, 0.8}, {0.17, 1}, {0.4, 1}, {0.57, 0.8}, {0.57, 0}}},
}

// write puts text with its left and top at a point.
func (brush painter) write(text string, left, top, height, thickness float64, paint colour) {
	for _, letter := range text {
		for _, stroke := range letters[letter] {
			placed := make([]point, len(stroke))
			for i, corner := range stroke {
				placed[i] = point{left + corner.across*height, top + corner.down*height}
			}
			brush.fill(line(thickness, placed...), paint)
		}
		left += 0.82 * height
	}
}
