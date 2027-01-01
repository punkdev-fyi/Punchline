# Implementation deviations

Where the software or the repository departs from its
[specification](docs/SPECIFICATION.md) or from the engineering datum version 3.1,
and faults found while the specification was written. All entries date from
1 January 2027.

An entry marked open has no decision from the author yet.

## Faults

The software does not do what the specification says. These are bugs, unless
marked fixed.

### F1: tracking and gestures were offered on Windows, where they do not work (fixed)

- **Rule:** DCU-016, an action is offered only where it works on the platform.
- **What happened:** with a Link 2 Pro on Windows, the menu listed both actions
  and took `F16` and `F17` from other applications. A press only logged an error.
- **Cause:** the offer depended on the camera model alone. The Windows camera
  control cannot send the commands.
- **Fixed:** 1 January 2027. The offer now also depends on whether the platform's
  camera control can send them. Not seen on a Windows machine with the camera.
- **Covering tests:** `TestInsta360WithoutVendorControlsOffersOnlyZoom`, and
  `TestVendorControlClaimMatchesTheControls`, which runs on both platforms.

### F2: Start at Login can show as on when macOS has turned it off

- **Rule:** DCU-037, the menu shows the true state.
- **What happens:** after the application is switched off under Login Items in
  System Settings, the menu still shows Start at Login as on.
- **Cause:** the menu checks only that the launch agent exists.
- **Likely fix:** not known. The system tool that shows the state needs
  administrator rights, which DCU-035 rules out.
- **Covering test:** none yet.

### F3: a settings problem could go unmentioned on Windows (fixed)

- **Rule:** DCU-029, the user is told when settings could not be read in full.
- **What happened:** when a hotkey could not be registered at the same start, only
  the hotkey problem was shown. The settings problem was in the log.
- **Cause:** the two notifications were alternatives in the start-up code.
- **Fixed:** 1 January 2027. One notification names both, each shortened to fit
  the length Windows shows. Not seen on a Windows machine.
- **Covering tests:** `TestStartupNoticeMentionsBothProblems`, and
  `TestNotificationTextLimitMatchesWindows` on Windows.

## Departures from the specification

### D1: `F21` to `F24` cannot be bound on macOS (open, SD1)

- **Rule:** DCU-006, support `F13` to `F24`.
- **Instead:** macOS supports up to `F20` and refuses the rest with a reason.
- **Why:** macOS has no key codes for them.
- **Options:** limit DCU-006 to `F20` on macOS, or look for a way to read those
  keys below the level of key codes, which would probably need a permission that
  DCU-035 rules out.
- **Recommendation:** limit DCU-006. Any pad can send `F13` to `F20` or MIDI.
- **Covering test:** the macOS key table test.

### D2: MIDI, tracking and gestures work on macOS only (open, SD2)

- **Rule:** the same features on both platforms; DCU-021, DCU-022 and DCU-024 to
  DCU-027.
- **Instead:** none of the three works on Windows.
- **Why:** they were built and tested on a Mac. Nothing known prevents them on
  Windows.
- **Options:** build them for Windows, or make them macOS features in the
  specification.
- **Recommendation:** build them.
- **Covering test:** none.

## Departures from the datum

The software was written before the datum was applied to it.

### D3: the repository does not meet every rule of the datum (open, SD3)

| Datum rule | State |
|---|---|
| 0.4 tests first | many tests were written after the code |
| 0.5 naming | short and single letter names are common |
| 0.8 typography | older documents, comments and some menu text use en or em dashes, and no scan runs in continuous integration |
| 0.10 and 0.11 unknown fields | the settings file ignores an unknown field and replaces an invalid one, and reports both, where the datum refuses them. DCU-032 describes this, so that a typing error does not disable the application |
| 0.10 fuzzing | the parsers of camera descriptors and MIDI messages have no fuzz harness |
| Part 2 documents | `TESTING.md` is in `docs`. `CHANGELOG.md`, `HARDWARE_COMPATIBILITY.md` and the evaluation record do not exist. Their content is spread over `docs/PLAN.md`, `docs/CONTROLS.md`, `docs/MIDI.md` and `docs/TESTING.md` |

- **Options:** bring everything into line now, or apply the datum to new work and
  bring older files into line as they change.
- **Recommendation:** the second, except for the missing documents and the
  typography scan, which are small and stop the gap growing.
