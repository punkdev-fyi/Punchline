# Actual contract evaluation

What was read or run to establish how the outside interfaces behave. It was written
on 1 January 2027, after most of the software, from records kept at the time and named
below. Where a version was not recorded, it says so.

- **Read**: taken from the source, header or official page.
- **Run**: observed on real hardware or a real system.
- **Not done**: named, with the reason.

## Environment

Read on 1 January 2027, on the Mac used for development.

| Item | Value |
|---|---|
| Operating system | macOS 27.3.1, build 26C91, arm64 |
| macOS SDK | 27.3 |
| Go | 1.27.5, and `go.mod` names 1.27.3 |
| mise, optional | 2026.12.16 |
| C compiler | Apple clang 21.0.0 (clang-2100.5.3.3) |

The Windows machine used in November 2026 was not recorded.

## Interfaces

| Interface | Source | How | Observations |
|---|---|---|---|
| USB Video Class 1.5 controls on macOS, through IOKit | SDK headers, and the camera | Read, Run | control needs no permission and works while another program has the video; [PLAN.md](../PLAN.md), macOS |
| `IAMCameraControl` on Windows | the camera | Run | works while another process holds the camera; [PLAN.md](../PLAN.md), phase 1 |
| Insta360 vendor controls | a community project, then snapshots of the camera | Read, Run | bytes for tracking and gestures confirmed, privacy not found; [CONTROLS.md](../CONTROLS.md) |
| RØDECaster Pro II pads over CoreMIDI | RØDE's guide, then the probe | Read, Run | 127 on press and 0 on release; [MIDI.md](../MIDI.md) |
| Carbon hotkeys | SDK headers, and the running application | Read, Run | need no permission, and take the key from other applications |
| Start at login on macOS | `SMAppService.h`, SDK 27.3 | Read, Run | see the experiment below |

## Experiment: whether macOS says that start at login was turned off

Run on 1 January 2027. `statusForLegacyURL:` was called by a small program of its own
for the launch agents on the Mac, without administrator rights.

- It answered 1, enabled, for Punchline, and 0 for a file that does not exist.
- It answered 3, not found, for two of the agents present. That answer, and 0, are
  therefore not taken to mean that the user turned an agent off.
- The header says that 2, requires approval, is the answer once a user has revoked
  consent. No agent on the Mac was in that state, so 2 was read, not seen.
- Later the same day Punchline was switched off in System Settings, and its menu
  showed that. Only an answer of 2 makes it do so, so **2 has now been seen**.

This corrects an earlier record, which said that the state needs administrator rights.

## Dependencies

Two. Both are pinned in `go.mod`, with their digests in `go.sum`.

### `golang.org/x/sys` v0.49.0

| Question | Answer |
|---|---|
| What it provides | Windows system calls and the registry |
| Why not the standard library | its `syscall` package lacks most of them |
| Maintenance and licence | the Go project, BSD 3-clause |
| Platforms | used in Windows builds only |
| Security | no network use, and no parsing of outside input |
| Tests | the Windows job in continuous integration builds and tests against it |
| Cost of replacing | the calls would be declared by hand in `internal/desktop` and `internal/uvc` |

### `github.com/punkdev-fyi/thyme-theme` v1.1.0

Recorded on 1 January 2027, when it was added. It is the first code shared with
another punkdev repository.

| Question | Answer |
|---|---|
| What it provides | the theme's colours, as constants. Punchline uses five |
| Why not the standard library | it has no such colours, and a copy kept here had already drifted |
| Maintenance and licence | punkdev's own repository, released the same day, MIT |
| Size | one Go file of constants, with no dependencies of its own |
| Platforms | all: it holds no code that runs |
| Security | nothing runs, and nothing is fetched while Punchline runs |
| Tests | `TestIconColoursMatchTheSpecification` compares drawn pixels with the specification, so a new version cannot change the icon unnoticed |
| Cost of replacing | five constants in `internal/icon` |

**Read**: its specification, `go.mod` and `thyme.go` at the tag, commit `56a8dbb`.
**Run**: the `thyme.go` that Go downloaded has the digest in the release's
`SHA256SUMS`, `38d322de...7cea68`.

## Reference implementations

The Front Buttons, also written in Go under the datum, was read on 1 January 2027 at
commit `4e96bee`. Its typography scan, its descriptive receiver names, its use of `t`
for tests and the layout of its documents were followed. The FtrIO repositories the
datum names were **not read**.

## Reproduction report, 1 January 2027

| Item | Result |
|---|---|
| Every check | `./build.sh` passes on macOS |
| Statement coverage | 73.3% of `internal`, on macOS |
| Fuzzing | three targets, about 20 seconds each, no failure |
| Checks proven | each new check and fuzz target was seen to fail on a planted fault |
| Renaming | every Go file compared before and after with its names blanked out: the same code |
| Skipped tests | `internal/camera/hwtest`, which needs a camera |
| Gates outstanding | those owed in [HARDWARE_COMPATIBILITY.md](../../HARDWARE_COMPATIBILITY.md) |

## Decisions still needed

SD2, SD4 and SD5, in [IMPLEMENTATION_DEVIATIONS.md](../../IMPLEMENTATION_DEVIATIONS.md).
