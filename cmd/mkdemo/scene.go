package main

import (
	"image"
	"image/draw"

	"github.com/punkdev-fyi/thyme-theme"
	"github.com/thescottbot/punchline/internal/icon"
)

const (
	canvasWidth  = 800
	canvasHeight = 560

	videoLeft, videoTop     = 80.0, 48.0
	videoWidth, videoHeight = 640.0, 360.0
)

var (
	desktop = hex(0x1d1a2b)
	pink    = hex(thyme.PrimaryText)
	edge    = hex(thyme.OutlineColour)
	panel   = hex(thyme.PanelFill)
	dim     = hex(0x6f6a86)
	skin    = hex(0xf4b071)
	shade   = hex(0xd98d55)
	ink     = hex(0x2b2036)
	hair    = hex(0x2f8f8b)
	white   = hex(0xfdf8ef)
)

func drawMoment(shown moment) *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, canvasWidth, canvasHeight))
	screen := painter{picture: picture, scale: 1}
	screen.fill(box(0, 0, canvasWidth, canvasHeight, 0), desktop)
	drawMenuBar(screen)
	drawCall(screen, shown)
	drawKey(screen, "F13", "1×", 262, shown.normalPressed)
	drawKey(screen, "F14", "4×", 418, shown.closeUpPressed)
	return picture
}

// drawMenuBar has Punchline's own icon among invented neighbours.
func drawMenuBar(screen painter) {
	screen.fill(box(0, 0, canvasWidth, 32, 0), hex(0x2a263b))
	for _, left := range []float64{20, 62, 104} {
		screen.fill(box(left, 13, 28, 6, 3), dim)
	}
	const side = 24
	draw.Draw(screen.picture, image.Rect(672, 4, 672+side, 4+side), icon.Image(side, icon.Active), image.Point{}, draw.Over)
	screen.fill(outline(box(712, 11, 20, 10, 3), 1.5), dim)
	screen.fill(box(714, 13, 12, 6, 1.5), dim)
	screen.fill(box(748, 13, 34, 6, 3), dim)
}

// drawCall is a call that does not exist, with nobody else in it.
func drawCall(screen painter, shown moment) {
	screen.fill(box(videoLeft-2, videoTop-2, videoWidth+4, videoHeight+50, 14), hex(0x3a3452))
	screen.fill(box(videoLeft, videoTop, videoWidth, videoHeight+46, 12), panel)
	frame := box(videoLeft, videoTop, videoWidth, videoHeight, 12)
	camera := painter{
		picture: screen.picture, scale: shown.zoom, clip: frame,
		originX: videoLeft + videoWidth/2, originY: videoTop + videoHeight/2,
	}
	drawRoom(camera)
	drawPerson(camera, shown.face)

	screen.fill(box(videoLeft+14, videoTop+videoHeight-38, 54, 24, 6), panel)
	screen.write("YOU", videoLeft+24, videoTop+videoHeight-31, 10.5, 2, white)

	const buttons = videoTop + videoHeight + 23
	for _, centre := range []float64{352, 400} {
		screen.fill(circle(centre, buttons, 15), hex(0x3a3452))
	}
	screen.fill(box(348, buttons-8, 8, 11, 4), white)
	screen.fill(curve(1.8, point{345, buttons}, point{352, buttons + 12}, point{359, buttons}), white)
	screen.fill(box(391, buttons-5, 12, 10, 2.5), white)
	screen.fill(line(3, point{406, buttons - 3}, point{406, buttons + 3}), white)
	screen.fill(circle(448, buttons, 15), hex(0xd8435f))
	screen.fill(curve(4.5, point{441, buttons + 2}, point{448, buttons - 5}, point{455, buttons + 2}), white)
}

// drawRoom is the background, in the camera's coordinates: 640 by 360 about 0.
func drawRoom(camera painter) {
	camera.fill(box(-330, -190, 660, 380, 0), hex(0x5b5687))
	camera.fill(box(-330, 118, 660, 80, 0), hex(0x4a4572))

	// A window with a moon.
	camera.fill(box(-272, -140, 124, 132, 6), hex(0xe9dcc4))
	camera.fill(box(-264, -132, 108, 116, 3), hex(0x232a52))
	camera.fill(circle(-186, -102, 15), hex(0xf7e7a6))
	camera.fill(circle(-179, -106, 13), hex(0x232a52))
	for _, star := range []point{{-246, -112}, {-226, -74}, {-180, -50}, {-250, -42}} {
		camera.fill(circle(star.across, star.down, 1.8), hex(0xf7e7a6))
	}
	camera.fill(line(5, point{-210, -132}, point{-210, -16}), hex(0xe9dcc4))

	// A shelf with books and a cactus.
	camera.fill(box(146, -42, 136, 8, 2), hex(0xe9dcc4))
	for i, spine := range []int{0xe2725b, 0x2f8f8b, 0xf2c14e, 0x8f7ad1} {
		tall := 44 - float64(i%3)*7
		camera.fill(box(156+float64(i)*14, -42-tall, 12, tall, 2), hex(spine))
	}
	camera.fill(box(236, -64, 28, 22, 4), hex(0xe2725b))
	camera.fill(box(241, -106, 18, 46, 9), hex(0x5fae6b))
	camera.fill(line(8, point{258, -78}, point{270, -78}, point{270, -92}), hex(0x5fae6b))
}

func drawPerson(camera painter, pose expression) {
	camera.originX += pose.lean * camera.scale

	// Jumper and neck.
	camera.fill(box(-104, 84, 208, 160, 62), hex(0xf2c14e))
	camera.fill(box(-18, 48, 36, 50, 14), shade)
	camera.fill(curve(9, point{-30, 88}, point{0, 112}, point{30, 88}), hex(0xd49a2a))

	// Ears, head and hair.
	for _, side := range []float64{-1, 1} {
		camera.fill(ellipse(side*53, 2, 10, 14), shade)
		camera.fill(ellipse(side*52, 2, 6, 9), skin)
	}
	camera.fill(ellipse(0, 4, 53, 61), skin)
	for _, curl := range []struct{ across, down, radius float64 }{
		{-44, -36, 15}, {-30, -53, 18}, {-8, -62, 20}, {16, -60, 19}, {35, -47, 17}, {47, -31, 12},
	} {
		camera.fill(circle(curl.across, curl.down, curl.radius), hair)
	}

	for _, cheek := range []float64{-33, 33} {
		camera.fill(ellipse(cheek, 20, 9, 5.5), hex(0xee9468))
	}
	drawEyes(camera, pose)
	camera.fill(curve(3, point{-2, 2}, point{9, 15}, point{-3, 15}), shade)
	drawMouth(camera, pose)
}

func drawEyes(camera painter, pose expression) {
	for _, side := range []float64{-1, 1} {
		centre := side * 20
		eye := ellipse(centre, -6, 12, 13)
		camera.fill(eye, white)
		camera.fill(both(eye, circle(centre+pose.lookX, -5+pose.lookY, 6.2)), ink)
		camera.fill(circle(centre+pose.lookX+2.2, -7.4+pose.lookY, 1.9), white)
		if pose.lids >= 1 {
			camera.fill(ellipse(centre, -6, 12.8, 13.8), skin)
			camera.fill(curve(2.6, point{centre - 10, -5}, point{centre, 3}, point{centre + 10, -5}), ink)
		} else if pose.lids > 0 {
			level := -19 + 27*pose.lids
			camera.fill(both(ellipse(centre, -6, 12.6, 13.6), above(level)), shade)
			camera.fill(both(outline(ellipse(centre, -6, 12, 13), 1.6), above(level+1)), ink)
			camera.fill(both(ellipse(centre, -6, 12.6, 13.6), line(2, point{centre - 14, level}, point{centre + 14, level})), ink)
		}
		// Round glasses.
		camera.fill(outline(circle(centre, -5, 17), 2.4), ink)

		raised, tilt := 0.0, 0.0
		if side > 0 {
			raised, tilt = 9*pose.raisedBrow, 3*pose.raisedBrow
		}
		camera.fill(curve(4.6, point{centre - 11, -25 - raised + tilt}, point{centre, -30 - raised}, point{centre + 11, -25 - raised - tilt}), hex(0x1f6765))
	}
	camera.fill(curve(2.4, point{-3.4, -7}, point{0, -10}, point{3.4, -7}), ink)
}

func drawMouth(camera painter, pose expression) {
	switch {
	case pose.deadpan:
		camera.fill(curve(3, point{-13, 35}, point{0, 34}, point{13, 33 - 2*pose.raisedBrow}), ink)
	case pose.talking > 0.35:
		open := 2 + 7*pose.talking
		mouth := ellipse(0, 34, 12, open)
		camera.fill(mouth, hex(0x6b2338))
		camera.fill(both(mouth, ellipse(0, 34+open, 9, open*0.8)), hex(0xe2725b))
	case pose.smile:
		camera.fill(curve(3, point{-14, 31}, point{0, 43}, point{14, 31}), ink)
	default:
		camera.fill(curve(3, point{-11, 34}, point{0, 38}, point{11, 34}), ink)
	}
}

// drawKey is a key and the zoom it gives. A key that is down sinks and lights up.
func drawKey(screen painter, name, zoom string, left float64, pressed bool) {
	const top, width, height = 478.0, 120.0, 56.0
	face, legend, sunk := hex(0x2f2a45), white, 0.0
	if pressed {
		face, legend, sunk = pink, panel, 6
		screen.fill(box(left-5, top-1, width+10, height+16, 15), hex(thyme.MutedPrimaryText))
	}
	screen.fill(box(left, top+8, width, height, 11), hex(0x12101c))
	screen.fill(box(left, top+sunk, width, height, 11), face)
	screen.fill(outline(box(left+1, top+sunk+1, width-2, height-2, 10), 1.6), edge)
	screen.write(name, left+16, top+sunk+18, 20, 3.4, legend)
	screen.write(zoom, left+80, top+sunk+22, 15, 2.4, legend)
}
