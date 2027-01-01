package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/thescottbot/punchline/internal/midi"
)

// control identifies one physical control as the host sees it: a source plus
// a CC or note number on a channel. Note On and Note Off count as one control.
type control struct {
	source  string
	family  string // "CC", "note", or the message kind
	channel uint8
	number  uint8
}

type counts struct {
	presses, releases int
	values            map[uint8]bool
}

// tally summarises messages per control, to answer: what does a pad send on
// press, does it send anything on release, and with which values.
type tally struct {
	order     []control
	byControl map[control]*counts
}

func newTally() *tally { return &tally{byControl: map[control]*counts{}} }

func (seen *tally) add(event midi.Event) {
	message := event.Message
	if message.Kind == midi.Other {
		return
	}
	family := message.Kind.String()
	switch message.Kind {
	case midi.ControlChange:
		family = "CC"
	case midi.NoteOn, midi.NoteOff:
		family = "note"
	}
	source := control{source: event.Source.Name, family: family, channel: message.Channel, number: message.Number}
	counted, ok := seen.byControl[source]
	if !ok {
		counted = &counts{values: map[uint8]bool{}}
		seen.byControl[source] = counted
		seen.order = append(seen.order, source)
	}
	if message.IsPress() {
		counted.presses++
	} else {
		counted.releases++
	}
	counted.values[message.Value] = true
}

func (seen *tally) String() string {
	if len(seen.order) == 0 {
		return "no channel messages received\n"
	}
	var listed strings.Builder
	listed.WriteString("summary per control (presses = CC > 0 or Note On > 0; releases = everything else):\n")
	for _, source := range seen.order {
		counted := seen.byControl[source]
		var values []int
		for value := range counted.values {
			values = append(values, int(value))
		}
		sort.Ints(values)
		number := fmt.Sprintf("#%d", source.number)
		if source.family == "note" {
			number = fmt.Sprintf("note %d", source.number)
		}
		fmt.Fprintf(&listed, "  %-32s %-5s ch %-2d %-9s presses %-3d releases %-3d values %v\n",
			source.source, source.family, source.channel, number, counted.presses, counted.releases, values)
	}
	return listed.String()
}
