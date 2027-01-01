# Hardware compatibility

What has been run on what, and when. Only the author adds a row saying a gate was
cleared.

## Gates cleared

| Date | Machine | Hardware | Gate | Cleared by | Commit |
|---|---|---|---|---|---|

None yet. What the author reported while the software was built is below, awaiting
their row.

## Run so far

On macOS 27, on one Apple silicon Mac.

| Hardware | What was run | Date | Evidence |
|---|---|---|---|
| Insta360 Link 2 Pro, firmware `v0.2.9.8_build3` | zoom across the whole range | November 2026 | read back from the camera, and the author watched the picture |
| Insta360 Link 2 Pro | tracking on and off | 2 December 2026 | the author: "Works both ways" |
| Insta360 Link 2 Pro | gestures on and off | 2 December 2026 | the author: "Works both ways" |
| RØDECaster Pro II | pads bound to zoom, pressed rapidly | 9 November 2026 | the author: "Works" |
| Insta360 Link 2 Pro and RØDECaster Pro II | the fixes up to commit `794fd60`, after being asked to try the pads, tracking, gestures, hover text and a quick replug | 1 January 2027 | the author: "All works". Which of these were tried was not written down |
| none needed | commit `9a6d7c1`: the muted icon and its words with hotkeys disabled, and Start at Login after Punchline was switched off in System Settings | 1 January 2027 | the author: "Both work, muted icon and start at login" |

On Windows, before the move to macOS:

| Hardware | What was run | Date | Evidence |
|---|---|---|---|
| Anker PowerConf C200 | raw zoom 100 to 400, also while another program held the camera | by 9 November 2026 | probe output, recorded in [docs/PLAN.md](docs/PLAN.md) |

## Owed

| Gate | Windows | macOS |
|---|---|---|
| Starts at login (criterion 3) | owed | owed: log out and in |
| Start at Login turned off in System Settings shows as off | does not apply | reported working on 1 January 2027, awaiting the author's row |
| Zoom while Teams or Discord has focus and shows the camera (criterion 7) | owed | owed |
| A rebound key survives a restart (criterion 8) | owed | owed |
| Everything changed since 9 November 2026 | owed | does not apply |
| Anker PowerConf C200: whether its highest zoom is really 4x | owed | owed |
| Logitech StreamCam: anything at all | owed | owed |
| macOS 14 to 26 | does not apply | owed |
