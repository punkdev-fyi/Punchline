# Punchline: specification

The contract of what Punchline is. Where the software does not do what these
files say, that is a bug.

## Applying the engineering datum

This specification applies the
[engineering datum](https://github.com/punkdev-fyi/datum/blob/main/ENGINEERING_DATUM.md)
version 3.1, dated 1 January 2027.

- Module A (memory unsafe languages) is not applied. The small native parts only
  call the operating system and parse no outside input beyond a fixed layout.
- Module B (several products in one repository) is not applied. There is one
  product.
- Beyond the datum, this subject requires checks on real cameras, and on a real
  call, that only the author can make.

Departures from the datum and from this specification, and faults found in the
software, are in
[IMPLEMENTATION_DEVIATIONS.md](../IMPLEMENTATION_DEVIATIONS.md).

## The files of this specification

They are one contract, read in this order. A later file names whatever it
replaces in an earlier one.

| File | Holds | Requirements |
|---|---|---|
| SPECIFICATION.md | the original contract | DCU-001 to DCU-015 |
| [SPECIFICATION_CAMERAS.md](SPECIFICATION_CAMERAS.md) | supported cameras, zoom levels, tracking, gestures | DCU-016 to DCU-023 |
| [SPECIFICATION_MIDI.md](SPECIFICATION_MIDI.md) | MIDI triggers | DCU-024 to DCU-027 |
| [SPECIFICATION_APPLICATION.md](SPECIFICATION_APPLICATION.md) | name, icon, menu, keys, settings, log, installation, diagnostics | DCU-028 to DCU-038 |

Requirement numbers are never reused. A new change takes the next number, in the
file it belongs to or in a new file added to this table.

## Where this came from

Version 0.5 was written by the author, under the name Disciplinary Close-Up,
before the repository existed. It was kept outside the repository until
1 January 2027, when it was brought in as this file and the other three files
were written from the changes made since.

The wording was put into the datum's form. These parts of version 0.5 were left
out, because they say how the software is built and not what it does:

- the programming language, the camera control and desktop interfaces of each
  operating system, and the native wrapper for the Insta360 kit
- the list of Insta360 kit functions, which the software does not use
- links to other projects offered as examples of camera control
- the implementation phases, whose state is in [PLAN.md](PLAN.md)

The three added files were written from the source code, the install scripts and
the records in [CONTROLS.md](CONTROLS.md), [MIDI.md](MIDI.md) and
[TESTING.md](../TESTING.md). Nothing in them was checked on a Windows machine when
they were written. Camera values marked as unconfirmed have not been seen on the
hardware.

# Purpose

A lightweight utility for macOS and Windows that zooms a webcam when a key is
pressed.

Its main use is an unannounced comic close-up during a Teams or Discord call,
with no visible gesture, no companion software and no break in the conversation.
It stays out of the way and acts only when triggered.

**MUST** give macOS and Windows equal priority, with the same features on both.

**MUST** put speed and reliability of the one interaction first: the punchline is
never delayed by its delivery mechanism. Its value is not how often it is used,
but how precisely it lands when it is.

# Cameras

## DCU-001: interchangeable cameras

**MUST** support different webcams behind one common contract, without changing
how hotkeys, settings, the tray or installation behave.

**MUST** provide for every camera:

- discovery and identification
- connection and disconnection
- its zoom capability and range
- absolute zoom
- its current zoom, where the camera reports it
- release of everything it holds

**MUST** express zoom to the rest of the application as a magnification. Values
particular to a camera stay inside that camera's own part.

**MUST** support every camera from one running application, with no separate
camera control process.

## DCU-002: supported cameras

**MUST** support the Logitech StreamCam and the Insta360 Link 2 Pro.

**MAY** support more models through the same contract.

DCU-016 replaces the order of priority given in version 0.5, which put the
StreamCam first, and holds the current list.

## DCU-003: choosing a camera

**MUST** select the only supported camera by itself when one is connected.

**MUST** let the camera be chosen from the tray when several are available.

**MUST** remember the chosen camera.

**MUST NOT** switch to another camera silently when the chosen one disconnects.

**MUST** reconnect by itself when the chosen camera returns.

**MUST** report a camera that is unsupported or unavailable without interrupting
the application.

## DCU-004: Logitech StreamCam

**MUST** control it directly, identified by USB ID `046d:0893`, with no Logitech
software.

**MUST** read its valid zoom values rather than assume them, and offer its 1x and
2x zoom. Both are unconfirmed on hardware.

**MUST** keep control of the zoom while another application uses the video, where
the system permits.

## DCU-005: Insta360 Link 2 Pro

**MUST** control it directly, without Insta360 Link Controller running.

**MUST** read the camera's valid zoom values before sending any, and map
magnification onto them.

**MUST** keep control of the zoom while Teams or Discord uses the video.

**GUIDANCE** Prefer the standard USB video controls to the manufacturer's kit
wherever they are enough.

# Behaviour

## DCU-006: global hotkeys

**MUST** provide system wide hotkeys that work while Teams, Discord or any other
application has focus, each bound independently.

**MUST** make each binding a single key press with no modifier. DCU-024 adds
MIDI as the other kind of binding.

**MUST** default to `F13` for normal framing and `F14` for close-up.

**MUST** support `F13` to `F24`, programmable macro pads and ordinary keyboards.
DCU-030 replaces the range of function keys for macOS.

**MUST** refuse a binding that is a duplicate or is unavailable.

**MUST NOT** consume input it is not bound to.

**MUST** keep bindings between launches.

## DCU-007: zoom

**MUST** send absolute zoom commands, never repeated steps.

**MUST** default normal framing to 1x, and close-up to the chosen camera's
highest magnification.

**MUST** allow the levels to be overridden for one camera.

**MUST** keep the time from key press to visible zoom as short as the camera
allows, and let a later command replace an earlier one.

**MUST NOT** assume that a camera can change zoom instantly.

## DCU-008: settings

**MUST** keep settings in a local file in the user's own folder for the platform.

**MUST** remember the bindings, the chosen camera, the zoom levels, and whether
hotkeys are enabled.

**MUST** work with sensible defaults before anything is configured.

# Interface

## DCU-009: a native utility

**MUST** feel native on each system, with a small footprint and a minimal
interface.

**MUST NOT** use a browser based interface, an embedded web server or a web view.

**MUST** keep desktop integration separate from camera control and application
logic, with settings, lifecycle and interface state each testable on their own.

**GUIDANCE** [Thyme](https://github.com/TheScottBot/Thyme) is the design
reference for the approach. Its clock window is not something to reproduce.

## DCU-010: tray and menu bar

**MUST** show an icon in the Windows notification area and the macOS menu bar.

**MUST** provide a menu that:

- shows the current camera and its connection state
- chooses a camera when several supported ones exist
- enables and disables hotkeys
- rebinds normal framing and close-up
- shows the current bindings
- quits

**MUST** be usable without a lasting window.

## DCU-011: rebinding

**MUST** work in this order: choose the action from the menu, capture the next
supported key, check it for conflicts, register it, save it only once it is
registered, then return to normal.

**MUST** let `Esc` cancel without changing anything.

**MUST** keep the previous binding working if registration fails.

**MAY** show a temporary prompt while capturing. A lasting settings window is not
needed.

# Lifecycle

## DCU-012: running in the background

**MUST** run without a lasting window.

**MUST NOT** let two instances control the same camera.

**MUST** survive a camera disconnecting and reconnecting.

**MUST** report a camera or hotkey fault without crashing, and avoid disrupting
an active call.

**MUST** release everything it holds and unregister hotkeys on exit.

**MUST** keep a small local diagnostic log.

**MUST NOT** use telemetry, cloud services or any network connection.

# Installation

## DCU-013: macOS

**MUST** provide a script that installs the application in a stable place,
creates its application bundle, registers and deregisters start at login,
uninstalls cleanly, and documents the permissions needed.

## DCU-014: Windows

**MUST** provide a script that installs the application in a stable place,
registers and deregisters start at login, uninstalls cleanly, and runs the
application with no visible console window.

## DCU-015: both platforms

**MUST** support installation equally on both.

**MUST** make installing and removing safe to repeat.

**MUST** limit start at login to the user, and avoid administrator rights where
practical.

**MUST** leave start at login registered when the application quits, and let it
be turned off separately.

**MUST** include anything native the application depends on, and document it.

**MUST NOT** register a temporary build folder to start at login.

# Out of scope

**MUST NOT** add, without a change to this specification:

- video capture, recording or image processing
- microphone or audio control
- general purpose webcam configuration
- firmware modification
- a full graphical settings interface
- shortcuts of several keys or with modifiers
- a browser based interface

Version 0.5 also excluded AI tracking and gesture recognition. DCU-021 and
DCU-022 replace that for two switches only: turning the camera's own tracking,
and its own gestures, on and off. Recognising or tracking anything in this
application stays out of scope.

# Acceptance criteria

Every criterion **MUST** pass on both macOS and Windows. Results are recorded in
[TESTING.md](../TESTING.md) under the same numbers. Criteria that need a camera, a
call or a login are author gates.

1. The platform's install script installs the application.
2. The tray or menu bar works with no lasting window.
3. The application starts at login.
4. A supported camera is detected and selected.
5. `F14` gives the close-up.
6. `F13` restores normal framing.
7. Hotkeys work while Teams or Discord has focus.
8. A rebound key still works after a restart.
9. Duplicate bindings and cancelling are handled safely.
10. Hotkeys can be disabled and enabled again from the tray.
11. The camera can be unplugged and plugged back in without a crash.
12. Cameras can be exchanged without changing application logic.
13. Everything works without the manufacturers' software.
14. Quitting from the tray ends the process.
15. Turning start at login off is respected.
16. Desktop integration is isolated from camera and application logic.

Criteria 17, 19 and 20 are in SPECIFICATION_CAMERAS.md, and 18 is in
SPECIFICATION_MIDI.md.
