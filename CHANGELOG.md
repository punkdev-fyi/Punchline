# Changelog

What changed, per tag. Nothing has been tagged yet. There is no contract with
another repository. The icon's colours come from the shared
[Thyme theme](https://github.com/punkdev-fyi/thyme-theme), version 1.1.0. Gates are in
[HARDWARE_COMPATIBILITY.md](HARDWARE_COMPATIBILITY.md).

## Unreleased

### Added

- Zoom from a hotkey on Windows and macOS: normal, close-up, and halfway on cameras
  that offer it.
- Cameras: Anker PowerConf C200, Insta360 Link 2 Pro and Logitech StreamCam.
- Tracking and gestures on and off for the Insta360 Link 2 Pro, on macOS.
- MIDI pads as bindings, on macOS.
- Tray and menu bar icon, rebinding, start at login, and install scripts.
- The specification, and git hooks and continuous integration that run every check.
- A drawn demonstration in the README, which `scripts/record-demo.sh` makes again.
- `mise.toml`, with one command for each everyday job. mise is optional.
- Checks for dashes and for names that say nothing, and fuzzing of every parser.

### Changed

- Renamed from Disciplinary Close-Up to Punchline.
- Function keys on macOS stop at `F20`.
- The muted icon uses the theme's muted colours, `#67476d` and `#68436f`, and the
  hover text and menu say that it is muted and why.
- The README is shorter. Every script option is in `docs/SETUP.md`, and the settings
  file in `docs/SETTINGS.md`.
- Names in the code say what they hold. Behaviour is unchanged.

### Fixed

- Start at Login shows as off when System Settings has turned it off, and choosing it
  opens the right page there.
- FAULT-1 and FAULT-3 to FAULT-15 in
  [IMPLEMENTATION_DEVIATIONS.md](IMPLEMENTATION_DEVIATIONS.md).

### Known limits

- MIDI, tracking and gestures do not work on Windows (D2).
- The StreamCam has never been tried, and nothing since 9 November 2026 has been run on
  a Windows machine.
