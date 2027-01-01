package main

import (
	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/camera/insta360"
	"github.com/thescottbot/punchline/internal/camera/powerconf"
	"github.com/thescottbot/punchline/internal/camera/streamcam"
	"github.com/thescottbot/punchline/internal/camera/uvcadapter"
	"github.com/thescottbot/punchline/internal/uvc"
)

// unsupportedCameras names connected cameras that none of the adapters supports.
func unsupportedCameras() []string {
	return uvcadapter.Unsupported(uvc.System(), powerconf.Model, streamcam.Model, insta360.Link2Pro)
}

// adapters lists the camera adapters compiled into the app.
func adapters() []camera.Adapter {
	backend := uvc.System()
	return []camera.Adapter{powerconf.New(backend), streamcam.New(backend), insta360.New(backend)}
}
