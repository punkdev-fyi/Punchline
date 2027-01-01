//go:build darwin

package midi

// CoreMIDI backend. CoreMIDI is multi-client, so listening never takes a
// device away from RØDE Central, a DAW or anything else.

/*
#cgo CFLAGS: -fblocks
#cgo LDFLAGS: -framework CoreMIDI -framework CoreFoundation
#include "coremidi_darwin.h"
*/
import "C"

import (
	"fmt"
	"sync"
	"time"
)

// Client listens to every MIDI source, including ones connected later.
type Client struct {
	mutex     sync.Mutex
	onEvent   func(Event)
	onChange  func([]Source)
	connected map[int32]Source
	sources   []Source
	closed    bool
}

var (
	activeMutex sync.Mutex
	active      *Client
)

// Open starts listening. onEvent runs on a CoreMIDI thread for every message
// and must not block. onChange (may be nil) runs when the set of sources
// changes. Source changes are reported on the run loop of the thread that
// called Open (the app's main thread; command-line tools call RunLoop).
// Only one Client may be open at a time.
func Open(onEvent func(Event), onChange func([]Source)) (*Client, error) {
	activeMutex.Lock()
	defer activeMutex.Unlock()
	if active != nil {
		return nil, fmt.Errorf("midi: already open")
	}
	client := &Client{onEvent: onEvent, connected: map[int32]Source{}}
	active = client
	if status := C.pl_midi_open(); status != 0 {
		active = nil
		return nil, fmt.Errorf("midi: CoreMIDI client: OSStatus %d", int(status))
	}
	client.Refresh() // the initial set is not a change
	client.mutex.Lock()
	client.onChange = onChange
	client.mutex.Unlock()
	return client, nil
}

// Refresh connects any new sources and reports whether the set changed.
// Safe from any goroutine; also called on CoreMIDI's setup-changed notice.
func (client *Client) Refresh() bool {
	count := int(C.pl_midi_source_count())
	var now []Source
	var name [256]C.char
	client.mutex.Lock()
	if client.closed {
		client.mutex.Unlock()
		return false
	}
	seen := map[int32]bool{}
	for i := 0; i < count; i++ {
		var sourceID C.int32_t
		if C.pl_midi_source(C.int(i), &sourceID, &name[0], C.int(len(name))) != 0 {
			continue
		}
		source := Source{ID: int32(sourceID), Name: C.GoString(&name[0])}
		seen[source.ID] = true
		if _, ok := client.connected[source.ID]; !ok {
			if status := C.pl_midi_connect(C.int(i), sourceID); status == 0 {
				client.connected[source.ID] = source
			} else {
				source.Fault = fmt.Sprintf("OSStatus %d", int(status))
			}
		} else {
			client.connected[source.ID] = source // name may change
		}
		now = append(now, source)
	}
	for id := range client.connected {
		if !seen[id] {
			delete(client.connected, id) // CoreMIDI drops the connection itself
		}
	}
	changed := !sameSources(now, client.sources)
	client.sources = now
	notify := client.onChange
	client.mutex.Unlock()
	if changed && notify != nil {
		notify(append([]Source(nil), now...))
	}
	return changed
}

func sameSources(first, second []Source) bool {
	if len(first) != len(second) {
		return false
	}
	for i := range first {
		if first[i] != second[i] {
			return false
		}
	}
	return true
}

// Sources returns the current sources.
func (client *Client) Sources() []Source {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	return append([]Source(nil), client.sources...)
}

// Close stops listening.
func (client *Client) Close() error {
	activeMutex.Lock()
	defer activeMutex.Unlock()
	client.mutex.Lock()
	if client.closed {
		client.mutex.Unlock()
		return nil
	}
	client.closed = true
	client.mutex.Unlock()
	C.pl_midi_close()
	if active == client {
		active = nil
	}
	return nil
}

// RunLoop runs the calling thread's run loop forever, for command-line tools
// that need source-change notifications. Call it from the thread that called
// Open, locked with runtime.LockOSThread.
func RunLoop() { C.pl_midi_run() }

func current() *Client {
	activeMutex.Lock()
	defer activeMutex.Unlock()
	return active
}

//export goMIDIEvent
func goMIDIEvent(sourceID C.uint32_t, status, first, second C.uint8_t) {
	client := current()
	if client == nil {
		return
	}
	pressedAt := time.Now()
	client.mutex.Lock()
	source, ok := client.connected[int32(sourceID)]
	notify := client.onEvent
	closed := client.closed
	client.mutex.Unlock()
	if closed || notify == nil {
		return
	}
	if !ok {
		source = Source{ID: int32(sourceID)}
	}
	notify(Event{Source: source, Message: Decode(byte(status), byte(first), byte(second)), At: pressedAt})
}

//export goMIDISetupChanged
func goMIDISetupChanged() {
	if client := current(); client != nil {
		client.Refresh()
	}
}
