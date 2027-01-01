# MIDI triggers: additions to the specification

Read after [SPECIFICATION_CAMERAS.md](SPECIFICATION_CAMERAS.md). It adds DCU-024
to DCU-027, for changes made on 9 November 2026.

It adds a second kind of binding to DCU-006 and DCU-011, which allowed only a
key.

The pads of a RØDECaster Pro II are the device this was made for and tested with.
What they send is recorded in [MIDI.md](MIDI.md).

## DCU-024: a key or a MIDI trigger

**MUST** let any action be bound to a key or to a MIDI trigger. Each action has
one binding, and setting one kind replaces the other.

**MUST** free an action's key for other applications once the action is bound to
MIDI.

**MUST** accept two kinds of trigger: a control change and a note, each on one
channel from 1 to 16 with one number from 0 to 127.

**MUST** write a trigger the same way in the menu and the settings file, such as
`MIDI CC 1/32` or `MIDI Note 10/36`: the kind, the channel, then the number.

**MUST** refuse a trigger already bound to another action.

## DCU-025: capturing a trigger

**MUST** accept whichever comes first while rebinding: a key or a MIDI press. The
prompt says so where MIDI is available.

**MUST** capture only a control change at its full value of 127, or a note being
struck. Knobs, faders and encoders send values in between, so turning one does
not bind it.

**MUST NOT** depend on any one maker's numbering. Whatever the pad sends is what
is bound.

## DCU-026: acting on a trigger

**MUST** act on the press: a control change above 0, or a note struck. Letting go
does nothing.

**MUST** match the kind, channel and number exactly, from any connected input.

**MUST** act as fast as a key, and ignore triggers while hotkeys are disabled or a
rebind is in progress.

## DCU-027: inputs

**MUST** listen to every MIDI input, including one connected later.

**MUST NOT** take an input away from other applications, where the system lets
several share it. MIDI messages also reach those applications, unlike hotkeys.

**MUST** show in the menu:

- the names of the inputs, when there are any, and why any of them could not be
  connected, which is also logged
- that no input is connected, when an action is bound to MIDI
- the fault, when MIDI could not start
- that MIDI is unavailable, when an action is bound to it on a platform without it

**MUST** keep keys working when MIDI fails.

**Criterion 18.** An action bound to a RØDECaster pad works from that pad,
including fast repeated presses. Its old key reaches other applications. A knob
turned while rebinding is ignored.
