# The application: additions to the specification

Read after [SPECIFICATION_MIDI.md](SPECIFICATION_MIDI.md). It adds DCU-028 to
DCU-038, for changes made up to 2 December 2026, and a decision on function keys
made on 1 January 2027. The muted icon's colours and words, and where the colours
come from, were also settled on 1 January 2027, in DCU-028 and DCU-029.

It replaces the name given in version 0.5, and the function keys DCU-006 requires
on macOS. Everything else here adds detail to DCU-006 and DCU-008 to DCU-015.

## DCU-028: name and icon

**MUST** be called Punchline wherever a name is shown.

**MUST** use one drawing for the tray icon, the menu bar icon and the macOS
application icon: a magnifying glass on a dark rounded tile with a neon pink
outline, in the colours below.

**MUST** take its colours from the
[Thyme theme](https://github.com/punkdev-fyi/thyme-theme/blob/v1.1.0/docs/SPECIFICATION.md),
version 1.1.0, when it is built, and never fetch them while it runs. The version is
given here because the theme requires every tool to name the one it uses.

| Part | When a press would act | Muted |
|---|---|---|
| Tile | `panel_fill`, `#12131c` | the same |
| Outline | `outline_colour`, `#f59ef3` | `muted_outline_colour`, `#67476d` |
| Magnifying glass | `primary_text`, `#f894f8` | `muted_primary_text`, `#68436f` |

The muted colours replace `#5c4f63` and `#6e6175`, which were Punchline's own. They
are about 2.3 to 1 against the tile, too faint to rely on.

**MUST** leave the inside of the lens clear at every size. The handle joins the
ring from outside.

**MUST** inset the macOS application icon within the margin other applications
use, so that it appears the same size as theirs.

**MUST** show the tray and menu bar icon in pink when a press would act, and muted
when hotkeys are disabled, the camera is not connected, or a hotkey could not be
registered.

**MUST** say in words, in both the icon's hover text and the menu, that the icon is
muted and every reason why, so that colour is never the only sign. The line reads
"Icon muted:" and then the reasons: hotkeys are disabled, the state of the camera,
a hotkey could not be registered. It is absent when the icon is pink. The icon is read at the size of a menu bar, on
light and dark backgrounds.

**MUST** hold in the hover text the name, the camera and its state, why the icon is
muted when it is, and each action's binding while hotkeys are enabled. Windows shows
at most 127 characters: bindings that do not fit are replaced as a whole by a pointer
to the menu, never cut short. If that is still too long, the camera's line is cut,
and never the reason the icon is muted.

## DCU-029: the menu

**MUST** hold, in this order:

1. the name, then the camera and its state
2. why the icon is muted, when it is; on macOS, a notice comes before it
3. the MIDI state from DCU-027, when there is something to say
4. any hotkey problem, and any failure to save settings
5. Select Camera, when there is a choice to make
6. Hotkeys Enabled
7. one Rebind entry for each action the camera offers, with its magnification
   where it has one and its current binding
8. Start at Login
9. Open Settings Folder
10. Quit

**MUST** order the actions as Normal Zoom, Halfway, Close-Up, Tracking On/Off,
Gestures On/Off.

**MUST** tell the user when settings could not be read in full: by a notification
on Windows, which waits for the tray icon at login, and by a line in the menu on
macOS, after the camera and its state.

**MUST** show a system alert saying why when the application cannot start.

**MUST NOT** show the application in the macOS Dock or application switcher.

## DCU-030: keys

**MUST** allow a single key without a modifier to be bound when it has a name in
this table. An ordinary key that is bound stops reaching other applications while
hotkeys are enabled, which is accepted.

| Keys | Names in the menu and the settings file |
|---|---|
| Function | `F1` to `F24` on Windows, `F1` to `F20` on macOS |
| Letters and digits | `A` to `Z`, `0` to `9` |
| Number pad | `Num0` to `Num9`, `NumMultiply`, `NumAdd`, `NumSubtract`, `NumDecimal`, `NumDivide`, and `NumEnter` on macOS |
| Editing | `Space`, `Tab`, `Enter`, `Backspace`, `Insert`, `Delete` |
| Moving | `Home`, `End`, `PageUp`, `PageDown`, `Up`, `Down`, `Left`, `Right` |
| Punctuation | `Minus`, `Equals`, `LeftBracket`, `RightBracket`, `Backslash`, `Semicolon`, `Quote`, `Backquote`, `Comma`, `Period`, `Slash` |
| Other | `Menu`, and on Windows `PrintScreen`, `ScrollLock`, `Pause` |
| Volume and media, Windows only | `VolumeMute`, `VolumeDown`, `VolumeUp`, `MediaNext`, `MediaPrevious`, `MediaStop`, `MediaPlayPause` |

Letters and punctuation mean the position of the key on a United States keyboard
on macOS. Names are read from the settings file in any case.

**MUST NOT** let `Esc` be bound, because it cancels rebinding.

The function keys replace `F13` to `F24` in DCU-006 for macOS, which has no codes
for the last four.

**MUST** refuse any other key that reaches the application while rebinding, and
say that it cannot be bound.

**MUST** refuse a name the platform cannot bind when it comes from the settings
file, and say that it is not available.

Some keys on macOS cannot be refused:

- Print Screen, Scroll Lock and Pause arrive as `F13`, `F14` and `F15`, and are
  bound under those names.
- Volume and media keys do not reach the application, so the prompt goes on
  waiting.

On Windows the two Enter keys cannot be told apart, and binding `Enter` takes
both.

**MUST** hold exactly the keys of the actions on offer, and release them all when
hotkeys are disabled.

**MUST** keep a key reserved for its action while the chosen camera does not offer
that action. Otherwise changing camera could leave two actions on one key.

## DCU-031: rebinding in detail

**MUST** cancel after 15 seconds without a press, leaving the binding as it was.

**MUST NOT** pass the captured key on to the application in use.

Modifiers on their own are ignored. A key pressed with one is bound without it.

**MUST** try again to take a key when an action is rebound to the key it already
has, and report failure if it is still unavailable.

**MUST** say what happened: the new binding, or why it was refused and what stays
bound.

On macOS a small panel asks for the press, and closing it or clicking elsewhere
cancels. Windows uses notifications and no window.

## DCU-032: the settings file

**MUST** be called `settings.json`, in the Punchline folder under the user's local
application data on Windows, or under Application Support in the user's Library on
macOS.

**MUST** hold these fields and no others:

| Field | Meaning | Allowed | Default |
|---|---|---|---|
| `version` | the format | 1 | 1 |
| `hotkeysEnabled` | whether hotkeys act | true or false | true |
| `normalKey` | binding | a key or MIDI trigger | `F13` |
| `closeUpKey` | binding | a key or MIDI trigger | `F14` |
| `halfwayKey` | binding | a key or MIDI trigger | `F15` |
| `trackingKey` | binding | a key or MIDI trigger | `F16` |
| `gesturesKey` | binding | a key or MIDI trigger | `F17` |
| `preferredCamera` | the chosen camera | up to 512 bytes | none |
| `normalZoom` | magnification | 1 to 16 | 1 |
| `halfwayZoom` | magnification | 0, or 1 to 16 | 0, the camera's halfway level |
| `closeUpZoom` | magnification | 0, or 1 to 16 | 0, the camera's highest |
| `cameraZoom` | overrides for one camera | `normal`, `halfway`, `closeUp`, each 0 or 1 to 16 | none |

In `cameraZoom`, 0 or a missing value means the general setting applies. Each entry
is named by the camera's identity as it appears in `preferredCamera`. One written
without a port also applies while an identical camera is connected.

**MUST** replace an invalid field with its default, ignore an unknown one, and
report both by name without repeating the content. Inside `cameraZoom` a bad value
loses only itself: the rest of that camera's values, and other cameras, are kept.

**MUST** put `normalKey` and `closeUpKey` back to their defaults when they are
equal, and leave the other bindings alone.

**MUST** set aside a file that is over 64 KiB, is not valid, has
anything after the settings or has another version, by renaming it `settings.json.invalid`, and start from the defaults.

**MUST** keep older bindings when a newer action's default key is already taken.
The newer action moves to the next free function key. The order of age is normal
and close-up, halfway, tracking, gestures.

**MUST NOT** leave a damaged or partial file if saving fails. The change still
applies until the application quits, and the menu and any rebinding say that it was
not saved.

Changes made by hand take effect at the next start.

## DCU-033: one instance

**MUST** run one instance for each user. A second launch ends by itself and points
to the first: Windows shows a notification, macOS opens the running menu.

**MUST** accept `-quit` on the command line to ask the running instance to quit,
cleanly and even while its menu is open.

**MUST** shut down in the same way at logout.

## DCU-034: the log

**MUST** keep `punchline.log` beside the settings, up to 1 MiB with one earlier
file.

**MUST** record starting and stopping, cameras connecting and releasing, each
action with how long it took, rebinds, and every fault.

The settings and the log hold the camera's identity, including its serial number
where it has one. Neither leaves the machine.

## DCU-035: permissions

**MUST** need no permission on macOS: not Input Monitoring, Accessibility or
Camera. No video is ever opened.

**MUST** need no administrator rights to install, run or remove on either
platform.

## DCU-036: installing and removing

**MUST** support macOS 14 or later on Apple silicon, and Windows 10 or later on
64 bit Intel, AMD and ARM processors. Only macOS 27 has been used. The Windows
versions are unconfirmed.

**MUST** put these on the machine and nothing else, and remove all of them on
uninstall:

| | Windows | macOS |
|---|---|---|
| Application | `Programs\Punchline` in the user's local application data | `Punchline.app` in the user's own Applications folder |
| Start at login | a start entry for the user | a launch agent for the user |
| Settings and log | as in DCU-032 | as in DCU-032 |

**MUST** let uninstalling keep the settings when asked.

**MUST** let installing use a ready built copy and skip starting the application.

**MUST** let installing leave start at login off. That also turns it off when an
earlier installation had it on.

**MUST** ask a running copy to quit before replacing it, and force it after
5 seconds.

**MUST** report on request whether the application is installed, running, and set
to start at login.

**MUST** remove a macOS copy left under the earlier name, Disciplinary Close-Up.

## DCU-037: start at login

**MUST** have one setting, which the menu and the install script both control.

**MUST** keep the running application open when the setting is turned off.

**MUST** refuse, and say why, when running from a temporary build.

**MUST** show the true state in the menu, including when the user has turned it
off in the system's own settings.

**MUST** say in the macOS menu when System Settings has turned it off. Choosing
the entry then opens Login Items in System Settings and says what to do there,
because the application cannot reverse that choice. It changes nothing else.

**MUST** have the install script's report, and turning it on from the script, say
the same. Windows lets the application reverse Task Manager's choice, so there
the entry turns it on again.

## DCU-038: diagnostic tools

**MUST** provide a camera probe that lists cameras with their zoom range, steps
through the range, times commands, and on macOS lists every control a camera
advertises.

**MUST** provide a MIDI probe that lists inputs, prints each message marked as a
press or a release, and sums up each control at the end.

**MUST** only read from a camera unless an option that changes something is given.

They are for finding out what hardware does. The application does not need them.
