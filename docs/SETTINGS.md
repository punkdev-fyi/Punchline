# Settings

The camera, the keys and whether they are on are changed from the menu. The zoom
levels are changed only here. Everything is kept in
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

## Keys

Any single key without modifiers can be bound: F1 to F24, letters, digits, numpad,
navigation, punctuation and media keys. Binding an ordinary key takes it away from
every other application while hotkeys are enabled; F13 to F24 avoid that.

On macOS the limit is F20, because the system has no key codes for F21 to F24. Print
Screen, Scroll Lock and Pause arrive there as F13, F14 and F15, and media and volume
keys can't be bound.

The menu has one Rebind entry for each action the selected camera offers, with its
magnification and key, such as `Rebind Halfway 2× (F15)…`. A PowerConf shows two
(Normal Zoom and Close-Up), and an Insta360 Link 2 Pro five. The new key is captured
and not passed to the application in front. On macOS a small "press a key" panel
shows while it waits.

The halfway, tracking and gesture keys are only registered while the selected camera
has those actions, so with other cameras they stay free for other applications.

A MIDI pad can be bound instead of a key: see [MIDI.md](MIDI.md).
