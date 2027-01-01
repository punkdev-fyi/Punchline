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
  Settings was tried by hand the same day, and the menu showed the true state.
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

### D3: older files did not meet the datum (closed, SD3)

- **Was:** short names throughout, dashes in older documents with no scan for them,
  parsers without a fuzz harness, and no changelog, hardware record or evaluation
  record. `TESTING.md` was in `docs`.
- **Decision:** 1 January 2027, bring the older files into line now.
- **Done:** 1 January 2027. Checks refuse short names and dashes, every parser is
  fuzzed in continuous integration, and the documents exist.
- **Covering tests:** `TestRepositoryNames`, `TestRepositoryProse`,
  `FuzzDescriptorParsers`, `FuzzDecode` and `FuzzLoad`.
- **Left as they are:** names that mirror an operating system's own, such as the
  fields of a Windows structure, and `t` and `f` for the testing package's types.
  What could not be closed is in D4 to D6.

### D4: the settings file tolerates what it does not know (open, SD4)

- **Rule:** datum 0.10 and 0.11, refuse unknown fields and give no silent default.
- **Instead:** an unknown field is ignored and an invalid value is replaced by its
  default. Both are reported to the user, so neither is silent. DCU-032 requires
  this.
- **Why:** a typing error in a file edited by hand would otherwise stop every hotkey.
- **Options:** keep DCU-032, or refuse the whole file.
- **Recommendation:** keep DCU-032.
- **Covering tests:** `TestInvalidFieldsFallBack` and
  `TestCameraZoomKeepsTheValidValues`.

### D5: early tests were written after the code (permanent)

- **Rule:** datum 0.4, a failing test comes first.
- **Instead:** most of the software built before 1 January 2027 was tested afterwards.
- **Why:** the datum was not applied yet. Only discarding and rewriting that code
  would meet the rule.
- **Since:** each fix made from 1 January 2027 began with a failing test.

### D6: one linter rather than the strictest set (open, SD5)

- **Rule:** datum 0.10, build clean under the strictest linting the language offers.
- **Instead:** `go vet`, `gofmt`, the race detector and the repository's own checks.
- **Why:** found while closing D3. A full linter is a new development tool and would
  need its own pass over the code.
- **Options:** add golangci-lint with every linter, or accept the present checks.
- **Recommendation:** add it, as its own piece of work.
- **Covering test:** none.
