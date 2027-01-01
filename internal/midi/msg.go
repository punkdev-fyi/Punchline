// Package midi receives MIDI input through each operating system's native
// MIDI API (macOS CoreMIDI; Windows to follow) and decodes channel messages.
// Like internal/uvc it is an OS-facing package; the decoding in this file is
// pure Go.
package midi

import (
	"errors"
	"fmt"
	"time"
)

// Kind is a channel message type.
type Kind uint8

const (
	Other Kind = iota // system, realtime or anything not decoded
	NoteOff
	NoteOn
	PolyPressure
	ControlChange
	ProgramChange
	ChannelPressure
	PitchBend
)

func (kind Kind) String() string {
	return [...]string{"other", "note off", "note on", "poly pressure", "CC", "program", "channel pressure", "pitch bend"}[kind]
}

// Message is one decoded short MIDI message.
type Message struct {
	Kind    Kind
	Channel uint8 // 1-16 for channel messages, 0 otherwise
	Number  uint8 // note, controller or program number
	Value   uint8 // velocity, controller value, pressure; pitch bend MSB
	Raw     [3]byte
}

// Decode decodes a short message from its status byte and up to two data
// bytes (as CoreMIDI's MIDI 1.0 UMP words and winmm's packed messages
// deliver them: always complete, no running status).
func Decode(status, first, second byte) Message {
	message := Message{Raw: [3]byte{status, first & 0x7f, second & 0x7f}}
	if status < 0x80 || status >= 0xf0 {
		return message
	}
	message.Channel = status&0x0f + 1
	message.Number, message.Value = first&0x7f, second&0x7f
	switch status & 0xf0 {
	case 0x80:
		message.Kind = NoteOff
	case 0x90:
		message.Kind = NoteOn
	case 0xa0:
		message.Kind = PolyPressure
	case 0xb0:
		message.Kind = ControlChange
	case 0xc0:
		message.Kind, message.Value = ProgramChange, 0
	case 0xd0:
		message.Kind, message.Number, message.Value = ChannelPressure, 0, first&0x7f
	case 0xe0:
		message.Kind, message.Number, message.Value = PitchBend, 0, second&0x7f
	}
	return message
}

// IsPress reports whether the message is a button press: a CC with a
// non-zero value or a Note On with non-zero velocity. CC value 0, Note Off
// and velocity-0 Note On are releases.
func (message Message) IsPress() bool {
	switch message.Kind {
	case ControlChange, NoteOn:
		return message.Value > 0
	}
	return false
}

// IsRealtime reports clock, start/stop, active sensing and similar
// single-byte system messages, which controllers can send continuously.
func (message Message) IsRealtime() bool { return message.Raw[0] >= 0xf8 }

func (message Message) String() string {
	switch message.Kind {
	case NoteOn, NoteOff, PolyPressure:
		return fmt.Sprintf("%s ch %d note %d value %d", message.Kind, message.Channel, message.Number, message.Value)
	case ControlChange:
		return fmt.Sprintf("CC ch %d #%d value %d", message.Channel, message.Number, message.Value)
	case ProgramChange:
		return fmt.Sprintf("program ch %d #%d", message.Channel, message.Number)
	case ChannelPressure, PitchBend:
		return fmt.Sprintf("%s ch %d value %d", message.Kind, message.Channel, message.Value)
	}
	return fmt.Sprintf("system %02X", message.Raw[0])
}

// Source is a MIDI input endpoint.
type Source struct {
	ID   int32  // stable per device where the OS provides it (CoreMIDI unique ID)
	Name string // display name, e.g. "RØDECaster Pro II MIDI Function"
	// Fault says why the source could not be connected; "" when it is heard.
	Fault string
}

// Event is a message received from a source.
type Event struct {
	Source  Source
	Message Message
	At      time.Time
}

var ErrUnsupportedPlatform = errors.New("midi: not implemented on this platform")
