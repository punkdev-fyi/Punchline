# Testing

## Automated

CI (`.github/workflows/ci.yml`) runs on every push and pull request:

| Job | Runs |
|---|---|
| test (macos-latest, windows-latest) | `./build.sh race`: gofmt, `go mod tidy` drift, `go vet`, `go test -race ./...`, every binary, Windows amd64/arm64 cross-builds with CGo off (as the install script builds), install-script syntax (bash); then 20 seconds of each fuzz target, and the PowerShell parser on the Windows script |
| lint (ubuntu) | shellcheck on the macOS script and `scripts/record-demo.sh` |
| hooks (ubuntu) | the git hooks' own tests, and every commit message since the rules began |

The git hooks run `./build.sh`, without the race detector, before each commit and push.

What the tests cover:

| Area | Tests |
|---|---|
| Core (`internal/app`) | selection, reconnection, supersession, enable/disable, rebinding (success / duplicate / unavailable / cancel / while disabled), the halfway level (offered and registered only for cameras that have one, overrides, levels while disconnected) |
| Shared shell logic (`internal/desktop/rebind.go`) | the rebind flow against a real core (success registers before persisting, Esc, unknown key, duplicate, key held elsewhere keeps the old binding, timeout, stale timeout, prompt failure, abort), hot key dispatch during a rebind, hot key table (replace only after success, ID wrap) |
| MIDI | decoder (`internal/midi`), MIDI bindings in `hotkey` and settings, core (key freed, press, gating), shared router against a real core (pad captured, knob and release ignored, press zooms without a UI hop, duplicate refused), menu line, probe summary |
| Menu model | every camera status line, per-camera zoom levels, hotkey problem, unavailable startup, tooltip, every state that mutes the icon explained in the menu and both hover texts |
| Icon | drawing at each size, clear lens, and the pink and muted colours against the specification |
| Camera models (`cmd/punchline`) | each real model's discovered levels and raw values (Insta360 halfway 2x, PowerConf none), the Insta360 tracking write (read-modify-write keeps the other 59 bytes, exact length, needs the vendor unit) and toggle (reads the real mode, refuses while switching), the gesture toggle (off remembers the mask, on restores it or all three), PowerConf without tracking, and that every model is wired into the app |
| Demonstration (`cmd/mkdemo`) | the story's order, each zoom following its key, and the README's GIF: its size, length, repeat and frames matching the story |
| Settings | defaults, round trip, invalid fields, halfway key moved off a clash, bad per-camera entries, failed save leaves no temp files, clone independence |
| macOS | key table coverage, LaunchAgent write/remove (against a temp `$HOME`), script plist = app plist, temporary-build refusal, single-instance lock and signalling, icon pixel conversion, USB path parsing and IOKit error text, opening a missing device |
| Windows | key table coverage (runs in CI) |
| Boundaries | `internal/repocheck`: OS code only in `desktop`/`uvc`, no network imports, core never imports adapters |

Not unit tested: the native glue that only runs inside the app (Cocoa / Win32 calls, the keyboard hook, IOKit / DirectShow I/O). That is covered by the hardware test, the probe and the acceptance checklist below.

Coverage (`go test -coverpkg=./internal/... ./...`): 73% of internal code on macOS; the core 93%, the shared rebind and hotkey code 100%.

### Fuzzing

Everything that reads outside input has a target. One is run at a time:

```bash
go test -run '^$' -fuzz '^FuzzDescriptorParsers$' -fuzztime 20s ./internal/uvc
```

```bash
go test -run '^$' -fuzz '^FuzzDecode$' -fuzztime 20s ./internal/midi
```

```bash
go test -run '^$' -fuzz '^FuzzLoad$' -fuzztime 20s ./internal/settings
```

### Repository checks

`internal/repocheck` runs with the tests and refuses imports that cross the
package boundaries, network imports, en and em dashes, runs of hyphens in prose,
names that are a single letter or say nothing, and a `mise.toml` that names another
Go than `go.mod`. Each rule has a test that plants a violation.

### Hardware test (opt-in)

```bash
PUNCHLINE_HW=1 go test -v -count=1 ./internal/camera/hwtest
```

Opens every supported camera connected, sets each level it offers, reads it back, checks each command takes under 100 ms, and leaves it at 1x. It skips without the variable, so CI never needs a camera. Last run (macOS, Link 2 Pro, with the installed app holding the camera at the same time): all levels exact, 0.2 to 0.3 ms per command.

## Hardware probes

Same commands on Windows and macOS, except where marked.

```powershell
go run ./cmd/uvcprobe                         # list cameras: raw zoom ranges, current value, open time
go run ./cmd/uvcprobe -sweep                  # find the visibly distinct levels: watch the preview and note where it changes
go run ./cmd/uvcprobe -cycle 6                # time absolute zoom commands
go run ./cmd/uvcprobe -device anker -sweep    # pick by name (or list number) when several cameras have zoom
go run ./cmd/uvcprobe -controls               # macOS: every control each camera advertises (privacy, pan/tilt, exposure...), values read with GET only
go run ./cmd/midiprobe                        # macOS: list MIDI sources, print messages, summary on Ctrl+C
```

Run the probe again while Teams or Discord shows the camera to confirm control
while the camera is streaming.

## Acceptance checklist

What has been run on which camera is in
[HARDWARE_COMPATIBILITY.md](HARDWARE_COMPATIBILITY.md). The criteria, under the same numbers, are in [SPECIFICATION.md](docs/SPECIFICATION.md) and
the files it lists.

| # | Check | Windows | macOS |
|---|---|---|---|
| 1 | Install with the platform script | | pass (install twice, uninstall twice, reinstall) |
| 2 | Tray icon, no window | | pass |
| 3 | Starts at login | | pending (log out and back in) |
| 4 | Detects and selects a supported camera (PowerConf C200 / Insta360 Link 2 Pro) | | pass (Link 2 Pro, auto-selected) |
| 5 | F14 = close-up | | pass (Link 2 Pro) |
| 6 | F13 = normal | | pass (Link 2 Pro) |
| 7 | Works while Teams / Discord has focus and is streaming | | pending |
| 8 | Rebind, restart, binding persists | | rebind pass; restart persistence pending |
| 9 | Duplicate binding refused; Esc cancels; timeout cancels | | pass |
| 10 | Disable / re-enable hotkeys from the tray | | pass |
| 11 | Unplug / replug: no crash, reconnects, status updates | | pass |
| 12 | Adapters exchangeable (Insta360 added without core changes) | pass (code) | pass (code: `internal/camera/insta360` + one line in `cmd/punchline/adapters.go`) |
| 13 | No Anker / Insta360 software installed or running | | pass |
| 14 | Quit ends the process | | pass (menu Quit and `-quit`, also with the menu open) |
| 15 | Start at Login off (tray or script) is respected | | plist removal verified; login check pending |
| 16 | Desktop isolated from camera / app logic (`internal/repocheck`) | auto | auto |
| 17 | Halfway (DCU-020): Insta360 menu shows 3 levels and F15 = 2×; PowerConf menu shows 2 and F15 reaches other apps | | |
| 18 | MIDI (DCU-024 to DCU-027): Rebind a level to a RØDECaster pad, the pad zooms, the old key reaches other apps, a knob turned during Rebind is ignored | n/a (planned) | pass (pad binding and zoom, incl. rapid alternating 1×/4× presses) |
| 19 | Tracking On/Off (DCU-021): with the Insta360 circle green, press F16 (or its pad): blue, tracking; press again: green, stops; after the camera drops tracking by itself, one press turns it back on; PowerConf menu shows no Tracking entry | n/a (planned) | pass (F16 toggles blue/green both ways) |
| 20 | Gestures On/Off (DCU-022): press F17 with gestures on: palm no longer toggles tracking; press again: they work again; Link Controller shows the same state | n/a (planned) | pass (F17 toggles both ways) |
