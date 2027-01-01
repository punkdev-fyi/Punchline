# Implementation deviations

Where the software or the repository departs from its
[specification](docs/SPECIFICATION.md) or from the engineering datum version 3.1,
and faults found while the specification was written. All entries date from
1 January 2027.

An entry marked open has no decision from the author yet.

## Faults

The software does not do what the specification says. These are bugs, unless
marked fixed.

### FAULT-1: tracking and gestures were offered on Windows, where they do not work (fixed)

- **Rule:** DCU-016, an action is offered only where it works on the platform.
- **What happened:** with a Link 2 Pro on Windows, the menu listed both actions
  and took `F16` and `F17` from other applications. A press only logged an error.
- **Cause:** the offer depended on the camera model alone. The Windows camera
  control cannot send the commands.
- **Fixed:** 1 January 2027. The offer now also depends on whether the platform's
  camera control can send them. Not seen on a Windows machine with the camera.
- **Covering tests:** `TestInsta360WithoutVendorControlsOffersOnlyZoom`, and
  `TestVendorControlClaimMatchesTheControls`, which runs on both platforms.

### FAULT-2: Start at Login showed as on when macOS had turned it off (fixed)

- **Rule:** DCU-037, the menu shows the true state.
- **What happened:** after the application was switched off under Login Items in
  System Settings, the menu still showed Start at Login as on. The status report
  of the macOS install script said the same.
- **Cause:** both checked only that the launch agent exists.
- **Correction, 1 January 2027:** this entry said that the state could only be read
  with administrator rights. That is true of the system's command line tool, but
  macOS also offers applications a call that needs none.
- **Fixed:** 1 January 2027. The menu and the script ask macOS. The switch in System
  Settings has not been tried by hand yet.
- **Covering tests:** `TestStartAtLoginShowsOffWhenTheSystemRefusesIt`,
  `TestChoosingARefusedEntryKeepsTheLaunchAgent` and
  `TestScriptStatusReportsWhatTheSystemAllows`.

### FAULT-3: a settings problem could go unmentioned on Windows (fixed)

- **Rule:** DCU-029, the user is told when settings could not be read in full.
- **What happened:** when a hotkey could not be registered at the same start, only
  the hotkey problem was shown. The settings problem was in the log.
- **Cause:** the two notifications were alternatives in the start-up code.
- **Fixed:** 1 January 2027. One notification names both, each shortened to fit
  the length Windows shows. Not seen on a Windows machine.
- **Covering tests:** `TestStartupNoticeMentionsBothProblems`, and
  `TestNotificationTextLimitMatchesWindows` on Windows.

### FAULT-4 to FAULT-15: found by a review against the specification (fixed)

All fixed on 1 January 2027, each with the covering test named. None has been seen
on a Windows machine.

| Fault | Rule | What was wrong | Covering test |
|---|---|---|---|
| FAULT-4 | DCU-018 | a camera that refused commands was reopened without a pause | `TestRefusingCameraIsRetriedWithPauses` |
| FAULT-5 | DCU-031 | rebinding to the same key reported success and took nothing | `TestRebindToTheSameKeyRegistersIt` |
| FAULT-6 | DCU-032 | a failed save was only logged | `TestUnsavedSettingsAreReported` |
| FAULT-7 | DCU-028 | the hover text cut off bindings and hid hotkey problems | `TestHoverTextIsNeverCutShort` |
| FAULT-8 | DCU-030 | keypad Enter bound Return on macOS | `TestKeypadEnterIsItsOwnKey` |
| FAULT-9 | DCU-032 | one bad setting reset others, and text after the settings was accepted | `TestCameraZoomKeepsTheValidValues`, `TestEqualKeysLeaveOtherBindingsAlone`, `TestTextAfterTheSettingsSetsTheFileAside` |
| FAULT-10 | DCU-029 | a failed start showed nothing | `TestStartFailureSaysWhatHappened` |
| FAULT-11 | DCU-029 | a Windows notice was lost when the tray icon was late | `TestNoticeWaitsForTheTray` |
| FAULT-12 | DCU-027 | a MIDI input that failed to connect was listed as working | `TestMIDIInputNamesSayWhichFailed` |
| FAULT-13 | DCU-003, DCU-017 | an identical camera made the chosen one drop, or took its place | `TestChosenCameraSurvivesItsTwin`, `TestTwinDoesNotTakeOver`, `TestTwinsAtStartNeedAChoice` |
| FAULT-14 | DCU-018 | a quick replug on macOS left the next press failing | `TestQuickReplugReconnects` |
| FAULT-15 | DCU-003 | an unsupported camera was not named | `TestUnsupportedCameraIsNamed` |

## Departures from the specification

### D1: `F21` to `F24` cannot be bound on macOS (closed, SD1)

- **Rule:** DCU-006 as it was, support `F13` to `F24`.
- **Instead:** macOS supports up to `F20` and refuses the rest with a reason.
- **Why:** macOS has no key codes for them.
- **Decision:** 1 January 2027, the specification requires up to `F20` on macOS.
  DCU-030 says so, and this is no longer a departure.
- **Covering test:** the macOS key table test.

### D2: MIDI, tracking and gestures work on macOS only (open, SD2)

- **Rule:** the same features on both platforms; DCU-021, DCU-022 and DCU-024 to
  DCU-027.
- **Instead:** none of the three works on Windows. Nor do the MIDI probe and the
  camera probe's listing of controls, which DCU-038 limits to macOS for the camera
  probe only.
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
