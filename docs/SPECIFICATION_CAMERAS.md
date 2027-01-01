# Cameras: additions to the specification

Read after [SPECIFICATION.md](SPECIFICATION.md). It adds DCU-016 to DCU-023, for
changes made up to 2 December 2026.

It replaces:

- the order of priority in DCU-002
- the statement in DCU-007 that close-up and normal framing are the only levels
- the exclusion of AI tracking and gestures, for the two switches in DCU-021 and
  DCU-022

## DCU-016: the supported cameras

**MUST** treat the Anker PowerConf C200 as the primary camera. Version 0.5 named
the StreamCam in error.

**MUST** support these cameras, each with the actions listed and no others:

| Camera | USB ID | Normal | Halfway | Close-up | Tracking | Gestures |
|---|---|---|---|---|---|---|
| Anker PowerConf C200 | `291a:3369` | 1x | none | 4x, unconfirmed | no | no |
| Insta360 Link 2 Pro | `2e1a:4c06` | 1x | 2x | 4x | yes | yes |
| Logitech StreamCam | `046d:0893` | 1x | none | 2x, unconfirmed | no | no |

**MUST** offer an action only where the chosen camera has it. An action that is
not offered has no menu entry, and its key stays free for other applications.

**MUST** offer an action only where it works on the platform in use.

**MUST** keep showing a camera's actions while it is disconnected, once it has been
seen since the application started. Until then only normal framing and close-up
are shown.

## DCU-017: recognising the same camera again

**MUST** identify a camera by its model and serial number, so that it is the same
camera after a restart or in another USB port.

**MUST** identify a camera that reports no serial number by its model alone while
it is the only one of its kind connected, so moving it to another port does not
lose it. The Link 2 Pro is one.

**MUST** tell two identical cameras without serial numbers apart by port while
both are connected.

**MUST** keep using the chosen camera when an identical one is plugged in or
unplugged, with its own zoom levels. When the chosen one is unplugged, the other
does not take its place.

**MUST** ask for a choice when identical cameras are both connected at the start
and nothing says which was chosen.

**MUST** name a connected USB camera that is not supported, in the log, and in the
menu when no supported camera is connected.

## DCU-018: framing when a camera connects

**MUST** set normal framing whenever the chosen camera connects or reconnects, so
the zoom always starts from a known state.

**MUST** leave the zoom as it is when the application quits.

**MUST** notice a camera being plugged in or unplugged within about a second, and
check again every 10 seconds in case the system did not say. A camera unplugged and
plugged back in between two looks counts as reconnected, where the system shows it.

**MUST** pause before trying again when a connected camera refuses a command: one
second at first, doubling with each failure in a row up to 10 seconds. The fault
is logged once, not at every try. Plugging a camera in ends the wait.

## DCU-019: zoom levels and commands

**MUST** spread magnification evenly across the camera's range: 1x is its lowest
value and the camera's highest magnification is its highest. A level beyond the
range becomes the nearest the camera has.

**MUST** keep the camera connected between presses, so that a press costs only
one command.

**MUST** let a newer zoom replace one not yet sent. Zoom, tracking and gestures
are separate: none of them cancels another.

**MUST NOT** hold up a key press while a camera command is in progress.

## DCU-020: halfway zoom

4x on the Link 2 Pro is too much for some shots.

**MUST** offer a third zoom level, named Halfway, on cameras that have one, with
`F15` as its default key.

**MUST** allow the level to be overridden for all cameras or for one. An override
does not give a halfway level to a camera that has none.

**Criterion 17.** With the Link 2 Pro chosen, the menu shows Halfway and its key
gives 2x. With the PowerConf chosen it is absent, and the key reaches other
applications.

## DCU-021: tracking on and off

The Link 2 Pro sometimes stops tracking without being asked. Restarting it
otherwise means reaching for the camera.

**MUST** provide one action, named Tracking On/Off, that switches the camera's own
AI tracking, with `F16` as its default key.

**MUST** read what the camera is doing on every press and switch to the opposite,
so the action stays right when the camera has changed by itself. Any mode other
than tracking counts as off.

**MUST** ignore a press while the camera is still changing mode, and log it.

**MUST** keep zoom working when a tracking command fails, and log the failure.

**Criterion 19.** With the camera's touch circle green, a press turns it blue and
the camera follows. Another press turns it green and the camera stops. After the
camera drops tracking by itself, one press restores it.

## DCU-022: gestures on and off

Talking with the hands triggers the camera's gestures by accident.

**MUST** provide one action, named Gestures On/Off, that switches the camera's own
hand gestures, with `F17` as its default key. The gestures are the palm
(tracking), the L (zoom) and the V (whiteboard).

**MUST** switch every gesture off when any is on, and remember which were on.

**MUST** switch the remembered gestures back on when all are off. All three come
on when nothing is remembered, which is the case after the application restarts
or the camera reconnects.

The camera keeps this setting itself, so it outlasts a restart of either.

**Criterion 20.** With gestures on, a press stops the palm from starting or
stopping tracking. Another press restores it.

## DCU-023: commands particular to one manufacturer

Tracking and gestures use commands that Insta360 does not publish. The values,
and how each was found, are in [CONTROLS.md](CONTROLS.md).

**MUST** find the camera's control by its published identity, never by assuming
its position.

**MUST** ask the camera for the size of a control and write exactly that many
bytes. A write of the wrong size can hang the camera.

**MUST** read a control before changing it and keep every byte not being changed,
because the rest holds the camera's live state.

**MUST NOT** write to a control whose purpose has not been confirmed on the
camera.
