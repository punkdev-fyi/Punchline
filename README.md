![Punchline: An unannounced webcam close-up, one key, mid-call](docs/banner.svg)

# Punchline

Keyboard-triggered webcam zoom from the system tray, for delivering an
unannounced close-up during Teams or Discord calls. Press **F14** for the
close-up, **F13** to return to normal framing, and on cameras that offer them
**F15** for a halfway zoom, **F16** to switch AI tracking on or off and **F17**
to switch hand gestures on or off. No companion
software, no window, no network.

Status: implemented on Windows and macOS (Apple Silicon). What it does is set by
the [specification](docs/SPECIFICATION.md), and anything that falls short of it is
in [IMPLEMENTATION_DEVIATIONS.md](IMPLEMENTATION_DEVIATIONS.md).
[docs/PLAN.md](docs/PLAN.md) holds the design decisions and progress,
[TESTING.md](TESTING.md) the checks,
[HARDWARE_COMPATIBILITY.md](HARDWARE_COMPATIBILITY.md) what has been tried on real
equipment, and [CHANGELOG.md](CHANGELOG.md) what changed.

## Supported cameras

| Camera | USB ID | Integration | Actions |
|---|---|---|---|
| Anker PowerConf C200 | 291a:3369 | standard UVC | normal 1×, close-up 4× (raw 100 to 400; magnification to be confirmed) |
| Logitech StreamCam | 046d:0893 | standard UVC | normal 1×, close-up 2× (not yet tested on hardware) |
| Insta360 Link 2 Pro | 2e1a:4c06 | standard UVC + one vendor control (no SDK) | normal 1×, halfway 2×, close-up 4× (raw 100 to 400), **tracking on/off**, **gestures on/off** (macOS; confirmed on hardware) |

Each camera model defines its actions: a halfway level (`HalfwayMagnification`),
AI tracking (`Tracking`) and gestures (`Gestures`, both vendor controls) are
offered only where the model has them.

**Tracking On/Off** toggles the Insta360's AI tracking with one button. Each
press reads the camera's actual mode first, so it stays right even when the
firmware has changed mode by itself: if the touch circle is green (not
tracking), a press turns it blue (tracking), and vice versa. Any other mode
(whiteboard, desk view) counts as not tracking. A press while the camera is
still switching (about a second after a change) is ignored. It writes the
camera's vendor mode control (read-modify-write at the control's exact
length), found by community reverse-engineering and confirmed on firmware
v0.2.9.8 (see [docs/CONTROLS.md](docs/CONTROLS.md)). macOS only for now: the
Windows backend can't send vendor requests yet.

**Gestures On/Off** switches the Insta360's hand gestures (palm for AI
tracking, L for zoom, V for whiteboard), so talking with your hands doesn't
trigger them. If any gesture is on, a press switches them all off and
remembers which were on; the next press switches those back on (all three
the first time). The setting is stored in the camera, so it stays as you left
it after a restart. Found by switching each gesture off in Insta360 Link
Controller between read-only snapshots; Link Controller isn't needed
afterwards.

## Install (Windows)

Needs Go 1.27+ to build from source. No administrator rights.

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1                         # build, install, start at login, launch
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action DisableStartup
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action EnableStartup
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action Status
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action Uninstall       # add -KeepSettings to keep settings
```

`-FromExe path\to\punchline.exe` installs a prebuilt binary; `-Arch arm64`
cross-builds. The program goes to `%LOCALAPPDATA%\Programs\Punchline`; start at
login is the per-user `Run` registry value. The script header lists every
change made to the system, and `Uninstall` reverses all of them.

## Install (macOS)

Needs Go 1.27+ and the Xcode command line tools (`xcode-select --install`) to
build from source. No administrator rights.

```bash
scripts/macos/punchline.sh                     # build, install, start at login, launch
scripts/macos/punchline.sh disable-startup
scripts/macos/punchline.sh enable-startup
scripts/macos/punchline.sh status
scripts/macos/punchline.sh uninstall           # add --keep-settings to keep settings
```

`--from-app path/to/Punchline.app` installs a prebuilt bundle;
`--no-launch` and `--no-startup` skip those steps. The app goes to
`~/Applications/Punchline.app` (ad-hoc signed, no Dock icon; find it with
Spotlight or in your home folder's Applications); start
at login is the LaunchAgent `~/Library/LaunchAgents/com.thescottbot.punchline.plist`,
the same file the menu's Start at Login toggle manages. The script header lists
every change made to the system, and `uninstall` reverses all of them.

**Permissions: none.** Hotkeys use Carbon hot keys (no Input Monitoring or
Accessibility), and zoom uses USB control requests (no Camera permission, since
no video is opened). macOS shows a "Background item added" notice when start at
login is first enabled. The item is listed under System Settings > General >
Login Items & Extensions; switching it off there stops it starting at login,
and the menu and `status` then say so.

No native libraries are bundled: the app links only to macOS system frameworks
(Cocoa, Carbon, IOKit), and the Insta360 SDK isn't needed.

## Using it

Click (or right-click) the magnifier in the notification area (Windows) or the
menu bar (macOS). It is neon pink
on a dark tile (the [Thyme theme](https://github.com/punkdev-fyi/thyme-theme)'s
colours) when a press would zoom, muted otherwise. When it is muted, the hover text
and the menu say why.
Windows 11 puts new tray icons in the overflow (^) area at first; drag it onto
the taskbar to keep it visible.

- **Camera** line: the selected camera and its connection state. With more than
  one supported camera, **Select Camera** chooses; the choice is remembered and
  the app never switches to another camera on its own.
- **Hotkeys Enabled**: turns the hotkeys off (the keys then reach other apps
  as normal).
- **Rebind …**: one entry per action the selected camera offers, with its
  magnification and key, e.g. `Rebind Halfway 2× (F15)…`. A PowerConf shows two
  (Normal Zoom, Close-Up); an Insta360 Link 2 Pro shows five (plus Halfway,
  Tracking On/Off and Gestures On/Off). Press the new key
  within 15 seconds; `Esc` cancels. The key is captured and not passed to the
  focused app. A key already used by another action, or held by another
  application, is refused and the old binding stays. The halfway, tracking and
  gesture keys are only registered while the selected camera has those actions,
  so with other cameras they stay free for other apps.
- **Start at Login**: the same setting the script manages.
- **Open Settings Folder**, **Quit**.

**MIDI (macOS):** any zoom level can be bound to a MIDI pad or button instead
of a key. Choose Rebind and press the pad: a CC that goes to 127, or a Note
On, is captured; knobs and faders are ignored. A level bound to MIDI frees its
key for other apps. Tested with RØDECaster Pro II SMART Pads set up as MIDI
triggers; CoreMIDI is shared, so RØDE Central can stay open. The menu shows
the MIDI inputs it hears. In settings the binding reads e.g.
`"closeUpKey": "MIDI CC 1/32"`. Windows MIDI is planned; see
[docs/MIDI.md](docs/MIDI.md).

Any single key without modifiers can be bound (F1 to F24, letters, digits, numpad,
navigation, punctuation, media keys). Binding an ordinary key takes it away from
every other application while hotkeys are enabled; F13 to F24 avoid that.
On macOS the limit is F20 (the OS has no key codes for F21-F24). Print Screen,
Scroll Lock and Pause arrive there as F13, F14 and F15, and media and volume keys
can't be bound. Rebinding on
macOS shows a small "press a key" panel. The Mac app needs no Input Monitoring,
Accessibility or camera permission.

## Settings

`%LOCALAPPDATA%\Punchline\settings.json` (Windows) or
`~/Library/Application Support/Punchline/settings.json` (macOS), written when
something changes:

```json
{
  "version": 1,
  "hotkeysEnabled": true,
  "normalKey": "F13",
  "halfwayKey": "F15",
  "trackingKey": "F16",
  "gesturesKey": "F17",
  "closeUpKey": "F14",
  "preferredCamera": "insta360:2e1a:4c06",
  "normalZoom": 1,
  "halfwayZoom": 0,
  "closeUpZoom": 0,
  "cameraZoom": { "insta360:2e1a:4c06": { "halfway": 2.5 } }
}
```

Zoom values are magnifications (1 to 16). `closeUpZoom: 0` means the camera's
maximum; `halfwayZoom: 0` means the camera model's halfway level. Setting
`halfwayZoom` doesn't add a halfway level to cameras that don't have one. An
older file without `halfwayKey` gets F15, or the next free F-key if F15 is
already bound. `cameraZoom` overrides per camera ID (0 or omitted = use the global
value). Values beyond a camera's range are clamped. Invalid fields fall back to
defaults and are logged; an unreadable file is renamed `settings.json.invalid`.
Edits take effect at next start.

Log: `punchline.log` in the same folder (1 MiB, one previous file kept).
Each zoom logs its command time.

## Development

```powershell
go test ./...                       # includes the import-boundary check (internal/repocheck)
PUNCHLINE_HW=1 go test -v ./internal/camera/hwtest   # opt-in: exercise the connected camera(s)
go run ./cmd/midiprobe              # macOS: list MIDI sources, print messages, summary on Ctrl+C
go run ./cmd/uvcprobe               # list cameras and their raw UVC zoom ranges
go run ./cmd/uvcprobe -sweep                # find a camera's visibly distinct zoom levels
go run ./cmd/uvcprobe -cycle 6              # time absolute zoom commands
go run ./cmd/uvcprobe -device anker -sweep  # pick by name (or list number) when several cameras have zoom
go run ./cmd/uvcprobe -controls             # macOS: every control each camera advertises, values read with GET only
```

This runs every check, and needs a POSIX shell, which Git for Windows includes:

```bash
./build.sh
```

Turn the git hooks on once per clone:

```bash
git config core.hooksPath .githooks
```

They run `build.sh` before each commit and push. They also want commit messages
written as `type(scope): summary` with a short body, refuse attribution lines,
and push only `main` and tags.

### With mise

[mise](https://mise.jdx.dev) is optional. It fetches the right Go and gives each
everyday job one command. Install it with `brew install mise`, then run `mise trust`
here once.

| Command | What it does |
|---|---|
| `mise run check` | Every check, then every program |
| `mise run check:race` | The same with the race detector, as continuous integration runs it |
| `mise run hooks` | Turns on the git hooks |
| `mise run refresh` | Builds, installs and restarts Punchline, which resets the camera's zoom (macOS) |
| `mise run status` | Shows what is installed and running (macOS) |
| `mise run remove` | Uninstalls Punchline and keeps its settings (macOS) |
| `mise run cameras` | Lists the cameras connected and their zoom |
| `mise run midi` | Shows what each MIDI pad sends (macOS) |

Each task only calls a script or command given above.

### Packages

| Path | Holds |
|---|---|
| `cmd/punchline` | entry point, wiring only |
| `cmd/uvcprobe` | hardware diagnostic |
| `cmd/midiprobe` | MIDI diagnostic (macOS for now) |
| `cmd/mkicon` | writes the macOS app icon set from `internal/icon` (used by the install script) |
| `docs/CONTROLS.md` | other camera controls (privacy via gimbal, gestures) probed on the Link 2 Pro |
| `internal/midi` | MIDI input (macOS CoreMIDI via CGo) and message decoding; groundwork for MIDI triggers, see [docs/MIDI.md](docs/MIDI.md) |
| `internal/app` | application core: selection, reconnection, zoom dispatch, hotkeys, rebinding |
| `internal/camera` | the camera interface; `mock`, `uvcadapter`, `powerconf`, `streamcam`, `insta360` implement it |
| `internal/uvc` | native UVC zoom access (Windows: DirectShow `IAMCameraControl`, pure Go; macOS: IOKit USB class requests via CGo) |
| `internal/zoom` | magnification ↔ raw value mapping |
| `internal/hotkey` | key names, actions, binding validation |
| `internal/settings` | settings file: defaults, validation, atomic save |
| `internal/desktop` | tray/menu bar, hotkey registration, key capture, startup; the only GUI/OS shell code (Windows: Win32 in pure Go; macOS: Cocoa + Carbon hot keys via CGo) |
| `internal/icon` | tray icon drawn into a pixel buffer |
| `internal/eventlog` | capped local log |
| `internal/repocheck` | enforces package boundaries, no network imports, typography and naming |
| `scripts/windows`, `scripts/macos` | install / startup / uninstall |

## Licence

MIT. See [LICENSE](LICENSE).
