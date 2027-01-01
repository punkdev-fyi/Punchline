# Camera controls: what else a button could drive

Status: tracking and gestures are built (DCU-021 to DCU-023 in
[SPECIFICATION_CAMERAS.md](SPECIFICATION_CAMERAS.md)). Everything else here is a
finding or an idea. Listed with
`go run ./cmd/uvcprobe -controls` (macOS, read-only: GET requests only).

## How the two switches work

**Tracking On/Off** toggles the Insta360's AI tracking with one button. Each
press reads the camera's actual mode first, so it stays right even when the
firmware has changed mode by itself: if the touch circle is green (not
tracking), a press turns it blue (tracking), and vice versa. Any other mode
(whiteboard, desk view) counts as not tracking. A press while the camera is
still switching (about a second after a change) is ignored. It writes the
camera's vendor mode control (read-modify-write at the control's exact
length), found by community reverse-engineering and confirmed on firmware
v0.2.9.8, as recorded below. macOS only for now: the
Windows backend can't send vendor requests yet.

**Gestures On/Off** switches the Insta360's hand gestures (palm for AI
tracking, L for zoom, V for whiteboard), so talking with your hands doesn't
trigger them. If any gesture is on, a press switches them all off and
remembers which were on; the next press switches those back on (all three
the first time). The setting is stored in the camera, so it stays as you left
it after a restart. Found by switching each gesture off in Insta360 Link
Controller between read-only snapshots; Link Controller isn't needed
afterwards.

## Insta360 Link 2 Pro (probed 2026-12-02, during a live call, no visible effect)

| Control | Range | Default | Value when probed |
|---|---|---|---|
| PanTilt (Absolute) | pan −145°…+145°, tilt −90°…+100° | 0°, 0° | pan −4.7°, tilt **−85°** |
| PanTilt (Relative) | advertised | | |
| Roll (Absolute) | −100…+100 | 0 | 0 |
| Roll (Relative) | advertised | | |
| Zoom (Absolute) | 100…400 (1× to 4×) | 100 | 100 |
| Focus (Absolute) | 0…100 | 50 | 78 |
| Focus, Auto | on/off | off (0) | on (1) |
| Brightness | 0…100 | 50 | 50 |
| Contrast | 0…100 | 50 | 50 |
| Hue, Saturation, Sharpness, White Balance Temperature (+ Auto), Power Line Frequency | advertised; values not read yet | | |

Not advertised: **Privacy**, Auto-Exposure Mode, Exposure Time, Gain,
Backlight Compensation.

Three vendor extension units, 11 controls each. Their meaning is defined by
Insta360 and not documented here; this is probably where AI tracking,
gesture control and Insta360's own privacy mode live:

- unit 9: `faf1672d-b71b-4793-8c91-7b1c9b7f95f8`
- unit 10: `e307e649-4618-a3ff-82fc-2d8b5f216773`
- unit 11: `a8bd5df2-1a98-474e-8dd0-d92672d194fa`

## What that means for privacy mode

| Approach | Link 2 Pro | Notes |
|---|---|---|
| Standard UVC Privacy control | **no** | not advertised |
| Black out via exposure / gain | **no** | not advertised; brightness 0 alone dims rather than blacks out |
| Tilt the gimbal away | possible, not private while streaming | Tilt reaches −90°, but the move and the desk are visible while the call is streaming; see below |
| Insta360's own privacy mode | unknown | Vendor extension units; would need the Link SDK or reverse engineering |

**How Insta360's privacy actually works:** when no app is streaming from the
camera (the call's camera switched off), the Link 2 Pro waits about ten
seconds, then tilts itself down. The −85° in the probe was that: the camera
had been switched off in the call during the probe. The order is what makes
it private. The stream ends first, so nobody sees the move. Tilting while
the stream is live would sweep past the room, then show the desk.

So **"tilt the gimbal away" is not a privacy mode on its own** while a call
is streaming: what the call sees has to go dark first. Options:

- **Insta360's vendor command:** Link Controller's privacy or sleep presumably
  uses one of the extension units above, and may blank the sensor before
  moving. If the Link SDK documents it, the same request can be sent
  directly over standard USB, with no SDK or Link Controller at run time.
  That needs research first.
- **The call app's own camera toggle:** for example Teams' shortcut. The
  camera then parks itself as above. But sending keystrokes to another app
  needs the Accessibility permission on macOS, which this app avoids so far.
- **Hide the move:** zoom in and dim (brightness 0) before tilting. It's only
  partial, since brightness 0 dims rather than blacks out.

## Other button ideas these controls allow (Link 2 Pro)

- **Nod / shake:** a short sequence of relative or absolute tilt (nod) or pan
  (shake) moves, then back.
- **Dutch angle:** roll to ±max for a dramatic tilted frame, then level.
- **Focus pull:** auto focus off, focus to an extreme, then back to auto.
- **Flashback:** saturation to 0 (black and white), then restore.
- **Look at the door:** a saved pan/tilt preset.

Each is a few absolute commands on standard UVC controls. They go through the
same per-camera adapter and worker as zoom, so a newer press still
supersedes an unsent one. The spec lists general-purpose webcam configuration
as out of scope; these are proposed as single-button gags, not a settings UI.

## Still to probe

- The Anker PowerConf C200: needs the Windows backend to read descriptors, or
  plug it into the Mac.
- Hue, saturation, sharpness and white balance values on the Link 2 Pro (the
  probe doesn't read those yet).

## Insta360 vendor controls: research and first snapshot (2026-12-02)

### What Insta360's SDK offers

The official [Link SDK](https://github.com/Insta360Develop/Link-SDK) supports
the Link 2 Pro (PID 0x4c06). It is closed source: prebuilt libraries and
headers only, with no unit, selector or payload values. Its API has all
three features we want:

- **Privacy:** `SetPrivacyMode(bool)` / `GetPrivacyMode`, plus an "extreme privacy" switch.
- **Gestures:** a master switch, `EnableAllGesture(bool)`, plus
  `EnableGestureWork(gesture, bool)` per gesture (palm, L, V).
- **Tracking:** `SetVideoMode` with modes normal 0, AI tracking
  (auto-composition) 1, whiteboard 4, overhead 5, desk view 6, auto-framing 7.
  Also composition style (head / half body / full body) and track speed.

### Community reverse-engineering

[vrwallace/Insta360-Link-1-and-2-Controller-for-Linux](https://github.com/vrwallace/Insta360-Link-1-and-2-Controller-for-Linux)
uses the same three extension unit GUIDs at units 9, 10 and 11, with values
confirmed from Windows traffic:

- **Unit 9, selector 2:** the mode control. Byte 0 is the mode (same numbers as the SDK enum), byte 1 a flag:
  - off: `00 00`
  - AI tracking: `01 00`
  - whiteboard: `04 01`
  - overhead: `05 03`
  - desk view: `06 10`
- **Unit 9, selector 19:** framing. 1 head, 2 half body, 3 full body.
- **Unit 9, selector 14:** gimbal reset (write `01`). Reported as unreliable,
  so follow it with an absolute pan/tilt to 0, 0.
- **Privacy and gestures:** no bytes published.
- **Cautions:**
  - always write exactly GET_LEN bytes; a wrong write can freeze the camera;
  - read-modify-write the mode struct rather than zero-filling it;
  - values may differ by firmware.

### This camera (firmware `v0.2.9.8_build3`, camera off / parked, read-only snapshot)

`go run ./cmd/uvcprobe -xu -device insta` read all three units (32
selectors each answered GET_LEN). Points that matter:

| Unit / selector | Size | Access | Value (off) | Reading |
|---|---|---|---|---|
| 9 / 2 | **61** bytes (vrwallace: 52) | get, set | `00 00 …` | mode = normal, not tracking. The size differs from vrwallace's firmware, so keep the rest of the struct untouched. |
| 9 / 19 | 1 | get, set | `02` | framing = half body |
| 9 / 14 | 1 | **set only** | none | consistent with "gimbal reset" (an action, not a state) |
| 9 / 3 | 234 | get, set | version and model strings | device info |

Many other 1 to 2 byte get/set selectors on units 9, 10 and 11 are candidates
for the gesture master switch and privacy. Diffing snapshots will tell
which.

### Plan to pin down each feature (read-only snapshots, diffed)

1. **Tracking:** camera on (any app streaming), snapshot; tap the touch
   circle to start tracking, snapshot; diff. We expect unit 9 / 2 byte 0
   to go `00` → `01`. That confirms the explicit "tracking on" and
   "tracking off" writes.
2. **Gestures:** snapshot, toggle gesture control in Insta360 Link
   Controller (or the SDK's test tool), snapshot, diff. Expect one
   boolean, the master switch.
3. **Privacy:** snapshot with privacy off and on (Link Controller's privacy
   button) and diff. Alternatively, find the selector `SetPrivacyMode` uses
   by static analysis of the SDK library. That means downloading it first.

Writing (SET_CUR) is a separate step, done only with the exact length and
read-modify-write, and only when you've agreed to it and aren't on a call.

### Tracking: confirmed by snapshots (2026-12-02)

Camera on and tracking (circle **blue**), then one tap on the touch circle
(circle **green**):

| Unit / selector | Blue (tracking) | Green (after tap) | Reading |
|---|---|---|---|
| **9 / 2, byte 0** | `01` | **`00`** | **mode: AI tracking → normal**, as reverse-engineered |
| **11 / 2** | `01` | **`00`** | a tracking on/off flag. It was also `00` while parked, so it isn't privacy. |
| 10 / 1, byte 4 | `01` | `03` | tracking or target state |
| 9 / 2, bytes 38 to 45 and 56 | change | change | live values inside the mode struct (offsets, flags), so read-modify-write is essential |
| 9 / 24 to 26 | change | change | gimbal position and state (the gimbal stops following) |

So **blue = AI tracking (mode 1), green = normal (mode 0)**. A "tracking on"
button (for when the circle has gone green) is: GET_CUR unit 9 / 2 (61
bytes), set byte 0 to `01` and byte 1 to `00`, SET_CUR the same 61 bytes,
then read back to confirm. Whether unit 11 / 2 also needs writing, or
follows on its own, is part of the first write test.

**Built:** the **Tracking On/Off** action (default F16) toggles from the
camera's actual mode, read on every press. It
was first tested with `uvcprobe -tracking on|off`: on settled in about 1 s
(the mode byte reads `ff` while switching), off in about 0.1 s. The unit
11 / 2 flag follows by itself, so only the mode control is written.

Not yet found at this point: the gesture switch (found later the same day, below)
and privacy, which is still not found. Both need a toggle in Insta360 Link
Controller (or the SDK's test tool) between snapshots.

### Gestures: found (2026-12-02)

Snapshots taken while switching each gesture off in Insta360 Link Controller,
one at a time:

| Step | Unit 9 / selector 5 | Binary |
|---|---|---|
| All three on | `0e` | `1110` |
| AI Tracking gesture off | `0c` | `1100` |
| Whiteboard gesture off | `04` | `0100` |
| Zoom gesture off | `00` | `0000` |

**Unit 9, selector 5 is a 1-byte gesture bitmask** (get, set). The bits
follow the SDK's `Gesture` enum:

| Bit | SDK gesture | Link Controller label |
|---|---|---|
| 1 (`0x02`) | Palm | AI Tracking |
| 2 (`0x04`) | L | Zoom |
| 3 (`0x08`) | V | Whiteboard |

(Bits 0 and 4 would be the SDK's deprecated OK and Rock gestures.)

The setting is stored in the camera: it read `0e` before Link Controller had
ever run. Opening Link Controller also set unit 9 / selector 6 (5 bytes,
one per gesture) from `00` to `01` each. It didn't change when gestures were
switched, so it's probably the gesture-to-function mapping. Leave it alone.

**Built:** the **Gestures On/Off** action (default F17) writes selector 5 (1
byte): `00` for off, and the remembered mask (`0e` for all three the first
time) for on. Same exact-length rule as the mode control.
