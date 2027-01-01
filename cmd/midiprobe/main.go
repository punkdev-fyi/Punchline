// Command midiprobe lists MIDI input sources and prints every message they
// send, to find out what a controller (such as RØDECaster Pro II pads) puts
// on the wire before binding it. It is a diagnostic, not part of the app.
//
//	midiprobe                 print messages until Ctrl+C, then a summary per control
//	midiprobe -list           list sources and exit
//	midiprobe -source rode    only sources whose name contains "rode"
//	midiprobe -all            include realtime messages (clock, active sensing)
//
// Listening is shared (CoreMIDI is multi-client): RØDE Central or a DAW can
// stay open.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/thescottbot/punchline/internal/midi"
)

// CoreMIDI reports source changes on the run loop of the thread that opened
// the client; keep main on the main thread and run its loop there.
func init() { runtime.LockOSThread() }

func main() {
	list := flag.Bool("list", false, "list sources and exit")
	all := flag.Bool("all", false, "include realtime messages (clock, active sensing)")
	only := flag.String("source", "", "only sources whose name contains this (case-insensitive)")
	flag.Parse()

	var (
		mutex  sync.Mutex
		seen   = newTally()
		events = make(chan midi.Event, 1024)
		start  = time.Now()
	)
	match := func(name string) bool {
		return *only == "" || strings.Contains(strings.ToLower(name), strings.ToLower(*only))
	}
	client, err := midi.Open(
		func(event midi.Event) {
			select {
			case events <- event:
			default: // never block CoreMIDI's thread
			}
		},
		func(sources []midi.Source) {
			fmt.Printf("%s  sources changed:\n", stamp(start))
			printSources(sources)
		})
	if err != nil {
		fmt.Fprintln(os.Stderr, "midiprobe:", err)
		os.Exit(1)
	}
	fmt.Println("MIDI sources:")
	printSources(client.Sources())
	if *list {
		client.Close()
		return
	}
	fmt.Println("listening; press pads now (Ctrl+C for the summary)")

	go func() {
		for event := range events {
			if !match(event.Source.Name) || (!*all && event.Message.IsRealtime()) {
				continue
			}
			mutex.Lock()
			seen.add(event)
			mutex.Unlock()
			edge := "release"
			if event.Message.IsPress() {
				edge = "PRESS"
			}
			if event.Message.Kind == midi.Other {
				edge = ""
			}
			fmt.Printf("%s  %-32s %-40s %-7s [% X]\n",
				stamp(start), event.Source.Name, event.Message, edge, event.Message.Raw[:rawLength(event.Message)])
		}
	}()
	go func() { // fallback in case a setup-changed notice is missed
		for range time.Tick(2 * time.Second) {
			client.Refresh()
		}
	}()
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		<-signals
		time.Sleep(50 * time.Millisecond) // let queued events print
		mutex.Lock()
		fmt.Print("\n" + seen.String())
		mutex.Unlock()
		client.Close()
		os.Exit(0)
	}()
	midi.RunLoop()
}

func printSources(sources []midi.Source) {
	if len(sources) == 0 {
		fmt.Println("  (none): is the device connected, and is MIDI enabled on it?")
	}
	for _, source := range sources {
		fmt.Printf("  %-40s id %d\n", source.Name, source.ID)
		if source.Fault != "" {
			fmt.Printf("    could not connect: %s\n", source.Fault)
		}
	}
}

func stamp(start time.Time) string {
	return fmt.Sprintf("%8.3fs", time.Since(start).Seconds())
}

func rawLength(message midi.Message) int {
	switch {
	case message.Kind == midi.ProgramChange || message.Kind == midi.ChannelPressure:
		return 2
	case message.Kind == midi.Other:
		return 1
	}
	return 3
}
