package main

// moment is one frame: how long it lasts, the camera's zoom, which key is down
// and what the face is doing.
type moment struct {
	hundredths     int
	zoom           float64
	closeUpPressed bool
	normalPressed  bool
	face           expression
}

// expression poses the face. lids runs from 0, open, to 1, a blink.
type expression struct {
	lookX, lookY float64
	lids         float64
	raisedBrow   float64
	talking      float64
	deadpan      bool
	smile        bool
	lean         float64
}

const frameLength = 10 // hundredths of a second

// storyboard is the joke in order: an ordinary call, the key, the close-up at
// once, a long look, the other key, and on as if nothing had happened.
func storyboard() []moment {
	var story []moment
	add := func(next moment) {
		next.hundredths = frameLength
		story = append(story, next)
	}
	mouth := []float64{0.2, 0.7, 0.4, 1, 0.5, 0.1, 0.8, 0.3}
	chat := func(count, blinkAt int, smile bool) {
		for i := 0; i < count; i++ {
			pose := expression{lookX: 2, lookY: 0.5, talking: mouth[i%len(mouth)], lean: float64(i/3%3) - 1, smile: smile}
			if i == blinkAt {
				pose.lids = 1
			}
			add(moment{zoom: 1, face: pose})
		}
	}
	stare := expression{deadpan: true, lids: 0.3}

	chat(24, 11, false)
	// The face turns to the camera as the key goes down.
	add(moment{zoom: 1, closeUpPressed: true, face: stare})
	add(moment{zoom: 1, closeUpPressed: true, face: stare})
	for i := 0; i < 30; i++ {
		pose := stare
		if i > 11 {
			pose.raisedBrow = min(1, float64(i-11)/4)
		}
		if i == 23 {
			pose.lids = 1
		}
		add(moment{zoom: 4, closeUpPressed: i < 2, normalPressed: i >= 28, face: pose})
	}
	for i := 0; i < 5; i++ {
		pose := stare
		pose.raisedBrow = 1
		add(moment{zoom: 1, normalPressed: i < 2, face: pose})
	}
	chat(21, 9, true)
	return story
}
