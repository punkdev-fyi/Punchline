// Command mkdemo draws the README's demonstration, docs/images/punchline-demo.gif.
// Everything in it is invented and drawn here: no camera, call or person is
// involved. Only the icon in the menu bar is Punchline's own, from internal/icon.
// scripts/record-demo.sh runs it:
//
//	mkdemo -out docs/images/punchline-demo.gif [-frames DIRECTORY]
package main

import (
	"flag"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

func main() {
	output := flag.String("out", "punchline-demo.gif", "file to write")
	frames := flag.String("frames", "", "existing directory to also write each frame to, as the finished GIF shows it")
	flag.Parse()
	if err := write(*output, *frames); err != nil {
		fmt.Fprintln(os.Stderr, "mkdemo:", err)
		os.Exit(1)
	}
}

func write(output, framesDirectory string) error {
	story := storyboard()
	pictures := drawStory(story)
	file, err := os.Create(output)
	if err != nil {
		return err
	}
	err = gif.EncodeAll(file, animate(story, pictures))
	if closeError := file.Close(); err == nil {
		err = closeError
	}
	if err != nil || framesDirectory == "" {
		return err
	}
	return writeFrames(output, framesDirectory)
}

// drawStory draws the frames side by side, as many at once as there are processors.
func drawStory(story []moment) []*image.RGBA {
	pictures := make([]*image.RGBA, len(story))
	var drawing sync.WaitGroup
	places := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, shown := range story {
		drawing.Go(func() {
			places <- struct{}{}
			defer func() { <-places }()
			pictures[i] = drawMoment(shown)
		})
	}
	drawing.Wait()
	return pictures
}

// writeFrames reads the finished file back and writes what a viewer sees at each
// frame, so that the GIF itself is checked and not the drawings behind it.
func writeFrames(source, directory string) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	animation, err := gif.DecodeAll(file)
	if err != nil {
		return err
	}
	shown := image.NewRGBA(image.Rect(0, 0, animation.Config.Width, animation.Config.Height))
	for i, change := range animation.Image {
		overlay(shown, change)
		picture, err := os.Create(filepath.Join(directory, fmt.Sprintf("frame-%03d.png", i)))
		if err != nil {
			return err
		}
		err = png.Encode(picture, shown)
		if closeError := picture.Close(); err == nil {
			err = closeError
		}
		if err != nil {
			return err
		}
	}
	return nil
}
