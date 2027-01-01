// Command uvcprobe lists video devices and exercises their UVC zoom control.
// It is a diagnostic for hardware verification, not part of the app.
//
//	uvcprobe                          list devices and zoom ranges
//	uvcprobe -sweep                   step through the range to find visible levels
//	uvcprobe -cycle 4                 alternate min/max, timing each command
//	uvcprobe -set 200                 set a raw zoom value
//	uvcprobe -device streamcam -sweep choose a device by list number or name
//	uvcprobe -controls                list every control each camera advertises and read
//	                                  the interesting values (GET only; changes nothing; macOS)
//	uvcprobe -xu -device insta        dump vendor extension unit controls (GET only; diffable)
//	uvcprobe -tracking on -device insta   Insta360: set AI tracking on/off (writes one vendor control)
//
// Without -device, the only camera that has a zoom control is used.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/thescottbot/punchline/internal/uvc"
)

func main() {
	wanted := flag.String("device", "", "device: list number ([0], [1], ...) or part of its name; default: the only camera with zoom")
	setValue := flag.Int("set", -1, "raw zoom value to set")
	cycle := flag.Int("cycle", 0, "alternate min/max this many times")
	sweep := flag.Bool("sweep", false, "step through the range one step per second")
	pause := flag.Duration("pause", 2*time.Second, "pause between cycle commands")
	reopen := flag.Bool("reopen", false, "with -cycle: open and close the device for every command")
	controls := flag.Bool("controls", false, "list advertised controls and read their values (read-only; macOS)")
	tracking := flag.String("tracking", "", "Insta360: on or off; sets the camera's mode by read-modify-write (macOS)")
	showVendor := flag.Bool("xu", false, "dump vendor extension unit controls: size, capabilities, current value (read-only; macOS)")
	flag.Parse()

	backend := uvc.System()
	nodes, err := backend.Enumerate()
	if err != nil {
		fail(err)
	}
	if *tracking != "" {
		if *tracking != "on" && *tracking != "off" {
			fail(fmt.Errorf("-tracking must be on or off"))
		}
		if err := setTracking(backend, pick(backend, nodes, *wanted), *tracking == "on"); err != nil {
			fail(err)
		}
		return
	}
	if *controls || *showVendor {
		for i, node := range nodes {
			if *wanted != "" && *wanted != strconv.Itoa(i) && !strings.Contains(strings.ToLower(node.Name), strings.ToLower(*wanted)) {
				continue
			}
			if *showVendor {
				showExtensionUnits(backend, node)
			} else {
				showControls(backend, node)
			}
		}
		return
	}
	if *setValue < 0 && *cycle == 0 && !*sweep {
		listDevices(backend, nodes)
		return
	}
	node := pick(backend, nodes, *wanted)
	openedAt := time.Now()
	control, err := backend.Open(node.Path)
	if err != nil {
		fail(err)
	}
	fmt.Printf("opened %s in %v\n", node.Name, time.Since(openedAt))
	limits, err := control.ZoomRange()
	if err != nil {
		fail(err)
	}
	fmt.Printf("range %+v\n", limits)
	switch {
	case *setValue >= 0:
		timed(control, int32(*setValue))
	case *cycle > 0:
		for i := 0; i < *cycle; i++ {
			value := limits.Max
			if i%2 == 1 {
				value = limits.Min
			}
			if *reopen {
				control.Close()
				started := time.Now()
				if control, err = backend.Open(node.Path); err != nil {
					fail(err)
				}
				fmt.Printf("  reopen %v\n", time.Since(started))
			}
			timed(control, value)
			time.Sleep(*pause)
		}
		timed(control, limits.Min)
	case *sweep:
		step := limits.Step
		if step <= 0 {
			step = 1
		}
		if steps := (limits.Max - limits.Min) / step; steps > 40 {
			step = (limits.Max - limits.Min) / 40
		}
		for value := limits.Min; ; value += step {
			if value > limits.Max {
				value = limits.Max // always finish exactly at the maximum
			}
			timed(control, value)
			time.Sleep(time.Second)
			if value == limits.Max {
				break
			}
		}
		timed(control, limits.Min)
	}
	control.Close()
}

func listDevices(backend uvc.Backend, nodes []uvc.Node) {
	if len(nodes) == 0 {
		fmt.Println("no video capture devices")
	}
	for i, node := range nodes {
		fmt.Printf("[%d] %s\n    usb %s  stable %s\n    path %s\n", i, node.Name, node.USBID(), node.StableID, node.Path)
		started := time.Now()
		control, err := backend.Open(node.Path)
		if err != nil {
			fmt.Printf("    open: %v\n", err)
			continue
		}
		open := time.Since(started)
		limits, err := control.ZoomRange()
		if err != nil {
			fmt.Printf("    zoom: %v (open %v)\n", err, open)
		} else {
			current, closeError := control.Zoom()
			fmt.Printf("    zoom min %d max %d step %d default %d current %d (%v)  open %v\n", limits.Min, limits.Max, limits.Step, limits.Default, current, closeError, open)
		}
		control.Close()
	}
}

// pick selects a device by index, by case-insensitive name fragment, or (when
// selection is empty) the only device exposing a zoom control.
func pick(backend uvc.Backend, nodes []uvc.Node, selection string) uvc.Node {
	if position, err := strconv.Atoi(selection); err == nil {
		if position < 0 || position >= len(nodes) {
			fail(fmt.Errorf("no device [%d]; run uvcprobe with no flags to list devices", position))
		}
		return nodes[position]
	}
	var matches []uvc.Node
	for _, node := range nodes {
		if selection != "" {
			if strings.Contains(strings.ToLower(node.Name), strings.ToLower(selection)) {
				matches = append(matches, node)
			}
			continue
		}
		if control, err := backend.Open(node.Path); err == nil {
			if limits, err := control.ZoomRange(); err == nil && limits.Max > limits.Min {
				matches = append(matches, node)
			}
			control.Close()
		}
	}
	switch len(matches) {
	case 1:
		return matches[0]
	case 0:
		if selection == "" {
			fail(fmt.Errorf("no camera with a zoom control found"))
		}
		fail(fmt.Errorf("no device name contains %q; run uvcprobe with no flags to list devices", selection))
	}
	var names []string
	for _, match := range matches {
		names = append(names, match.Name)
	}
	fail(fmt.Errorf("several devices match (%s); use -device with a list number", strings.Join(names, ", ")))
	return uvc.Node{}
}

func timed(control uvc.Control, value int32) {
	started := time.Now()
	err := control.SetZoom(value)
	delay := time.Since(started)
	got, readError := control.Zoom()
	fmt.Printf("  set %d in %v err=%v  readback %d (%v)\n", value, delay, err, got, readError)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "uvcprobe:", err)
	os.Exit(1)
}
