![Punchline: An unannounced webcam close-up, one key, mid-call](docs/banner.svg)

# Punchline

One key zooms your webcam in during a Teams or Discord call, for a close-up nobody
was warned about. Another puts it back. It lives behind a small icon in the Windows
tray or the macOS menu bar.

No companion software, no window, no network.

<p align="center">
<img src="docs/images/punchline-demo.gif" alt="A cartoon person chats on a video call. The F14 key goes down and the picture jumps to a close-up of their deadpan face, which slowly raises an eyebrow. The F13 key goes down, the picture returns to normal and they carry on, smiling">
</p>

<p align="center"><em>A demonstration, drawn and not filmed: the person, the call and the keys are
invented. The pink icon in the menu bar is Punchline's own.</em></p>

| Key | What it does |
|---|---|
| `F14` | Close-up |
| `F13` | Back to normal |
| `F15` | Halfway, on cameras that offer it |
| `F16` | AI tracking on or off, on cameras that offer it |
| `F17` | Hand gestures on or off, on cameras that offer it |

## Supported cameras

It runs on Windows, and on Macs with Apple silicon.

| Camera | USB ID | What it can do |
|---|---|---|
| Insta360 Link 2 Pro | 2e1a:4c06 | Normal, halfway 2×, close-up 4×; tracking and gestures on macOS |
| Anker PowerConf C200 | 291a:3369 | Normal, close-up 4× (still to be confirmed) |
| Logitech StreamCam | 046d:0893 | Normal, close-up 2× (never tried on a real one) |

- **Tracking** switches the camera's own AI tracking, whatever state it was left in.
- **Gestures** stops the camera reacting when you talk with your hands.

[docs/CONTROLS.md](docs/CONTROLS.md) says how both work, and
[HARDWARE_COMPATIBILITY.md](HARDWARE_COMPATIBILITY.md) what has been tried on real
equipment.

## Install

You need [Go](https://go.dev/dl/) 1.27 or later, and no administrator rights. Each
command builds Punchline, installs it for you alone, starts it, and has it start at
login.

On Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1
```

On macOS, which also needs the Xcode command line tools (`xcode-select --install`):

```bash
scripts/macos/punchline.sh
```

**macOS permissions: none.** It never opens the video, so it needs no Camera
permission, and its hotkeys need neither Input Monitoring nor Accessibility. macOS
only tells you that a background item was added.

[docs/SETUP.md](docs/SETUP.md) has the other options, such as not starting at login,
and uninstalling, which reverses every change.

## Using it

Click the magnifying glass. It is pink when a key press would zoom and muted when it
wouldn't, and the menu and hover text say why.

- **Select Camera** appears when there is a choice. Punchline remembers it, and never
  switches camera by itself.
- **Hotkeys Enabled** turns the keys off, so other applications get them back.
- **Rebind** changes the key for one action. Press the new one within 15 seconds, or
  `Esc` to cancel. A key that is already taken is refused, and the old one stays.
- **Start at Login**, **Open Settings Folder** and **Quit** do what they say.

Any single key will do, but other applications can't use it while hotkeys are
enabled. `F13` and above are safest, up to `F20` on macOS.

On macOS a MIDI pad works instead of a key: choose Rebind and press the pad. See
[docs/MIDI.md](docs/MIDI.md).

Zoom levels, including different ones for each camera, are set in a file:
[docs/SETTINGS.md](docs/SETTINGS.md).

## Documents

| | |
|---|---|
| [docs/SPECIFICATION.md](docs/SPECIFICATION.md) | The contract of what Punchline is |
| [IMPLEMENTATION_DEVIATIONS.md](IMPLEMENTATION_DEVIATIONS.md) | Where it falls short of that |
| [docs/PLAN.md](docs/PLAN.md) | Design decisions, packages and progress |
| [TESTING.md](TESTING.md) | The checks, and the camera and MIDI probes |
| [CHANGELOG.md](CHANGELOG.md) | What has changed |

## Working on it

`./build.sh` runs every check. It needs a POSIX shell, which Git for Windows includes.
Turn the git hooks on once per clone:

```bash
git config core.hooksPath .githooks
```

They run it before each commit and push, want commit messages written as
`type(scope): summary` with a short body, refuse attribution lines, and push only
`main` and tags.

[mise](https://mise.jdx.dev) is optional. After `mise trust`, it fetches the right Go,
and `mise tasks` lists a command for each everyday job, such as `mise run check`.

## Licence

MIT. See [LICENSE](LICENSE).
