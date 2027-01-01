# Plan and status

The contract is [SPECIFICATION.md](SPECIFICATION.md) and the files it lists. This
file holds how it is built and how far it has got. Development started on
Windows; macOS second.

Correction to specification version 0.5, now DCU-016: the primary camera is the **Anker PowerConf C200** (291a:3369),
not the Logitech StreamCam. The StreamCam adapter is kept but has not been
tested on hardware. Insta360 Link 2 Pro remains the second camera.

## Decisions

| Topic | Decision |
|---|---|
| Module | `github.com/thescottbot/punchline`; binary `punchline`; display name "Punchline" (renamed from the spec's "Disciplinary Close-Up", user decision 2026-11-09) |
| Targets | Windows amd64 + arm64; macOS Apple Silicon only (no Intel) |
| Windows camera control | DirectShow `IAMCameraControl` (`CameraControl_Zoom`) through the in-box UVC driver, pure Go COM, no CGo. All COM on one locked OS thread. |
| Device identity | `adapter:vvvv:pppp:SERIAL` (Windows: from the parent USB device's instance ID; macOS: the `USB Serial Number` property). A camera without a serial is `adapter:vvvv:pppp`, so it survives a port change; the port is added only while two identical serial-less cameras are connected. |
| Zoom mapping | Magnification mapped linearly onto the raw UVC range: 1× = min, model max = max; step-aligned and clamped. Max magnification is known per model (UVC does not report it). |
| Latency | Camera opened once and kept open (open ≈ 100 to 270 ms; a command ≈ 1 to 26 ms). One worker per camera with a single-slot mailbox: a newer press supersedes an unsent one. Hotkey handling never waits on the camera. |
| On connect / reconnect | Apply normal framing. Quit leaves the zoom as it is. |
| Selection | Auto-select and persist the only camera; never switch away from a chosen camera that disconnects; reconnect when it returns. |
| Windows hotkeys | `RegisterHotKey`, no modifiers, `MOD_NOREPEAT`. A key held by another app is reported as unavailable. Disabled = unregistered. |
| Rebinding | Temporary `WH_KEYBOARD_LL` hook captures the next key system-wide (no window), swallows it, 15 s timeout, Esc cancels. Register new before releasing old; persist only after registration. |
| Bindable keys | Any single non-modifier key (user decision: hijacking ordinary keys is accepted). |
| Zoom levels | Normal and Close-Up on every camera; a third **Halfway** level (default key F15) on models that define one: the Insta360 Link 2 Pro at 2× (user request: 4× is too much for some shots). Not on the PowerConf or StreamCam. The level is part of the model (`uvcadapter.Model.HalfwayMagnification`) and reported at discovery (`DeviceInfo.Zoom`), so the menu shows the right levels even while the camera is disconnected. Settings: `halfwayKey`, `halfwayZoom` (0 = model's level), `cameraZoom[id].halfway`. |
| Shared shell logic | The rebind flow (`rebinder`) and hot key bookkeeping (`hotkeyTable`, `dispatchHotkey`) live in `internal/desktop/rebind.go`, shared by both shells and unit tested. Each shell supplies only its native parts: macOS a capture panel and Carbon hot keys; Windows a low-level keyboard hook and `RegisterHotKey`. |
| CI | GitHub Actions on macOS and Windows runners (race tests, vet, builds, script syntax) plus a lint job; see [TESTING.md](../TESTING.md). |
| AI tracking | A fourth action, **Tracking On/Off** (default F16), offered only on models with a vendor tracking control: the Insta360 Link 2 Pro. One button toggles (user request), reading the camera's actual mode on every press so it stays correct when the firmware drops tracking by itself (the touch circle turns green). Other modes count as off; presses while the mode reads "switching" (`ff`) are ignored. `uvcadapter.VendorMode` does a read-modify-write of the model's vendor mode control at its exact GET_LEN (61 bytes on this firmware), changing bytes 0 to 1. The worker has separate zoom and tracking slots, so neither supersedes the other. macOS only (the Windows backend has no vendor requests yet). Bytes from community reverse-engineering, confirmed on the camera; see CONTROLS.md. |
| Hand gestures | A fifth action, **Gestures On/Off** (default F17), offered only on models with a vendor gesture bitmask: the Insta360 Link 2 Pro (unit 9 / selector 5; bit 1 palm, bit 2 L, bit 3 V). User request: gestures trigger by accident while talking. Off clears the mask and remembers it; on restores it (all three the first time). Each camera feature has its own worker slot (`connection.features`), so tracking, gestures and zoom never cancel each other. macOS only. |
| Hotkey registration | `Core.SyncHotkeys` registers exactly the keys the selected camera offers. The shells call it on their UI thread from the state-changed handler, because registration is thread-bound on both platforms and the change is detected on the camera monitor goroutine. A key that fails is not retried until bindings, levels or the enabled state change. |
| Start at login | Windows: HKCU `Run` value; tray toggle and script manage the same value; Task Manager's `StartupApproved` override is honoured and cleared on enable. Refused when running from a temporary build. |
| Single instance | Named mutex; a second launch notifies the first and exits. `punchline -quit` closes a running instance cleanly. |
| Device changes | `WM_DEVICECHANGE` (debounced) plus a 10 s fallback poll. |
| Uninstall | Reverses every system change the app or script makes (listed in the script header). |

## Packages

| Path | Holds |
|---|---|
| `cmd/punchline` | entry point, wiring only |
| `cmd/uvcprobe` | hardware diagnostic |
| `cmd/midiprobe` | MIDI diagnostic (macOS for now) |
| `cmd/mkicon` | writes the macOS app icon set from `internal/icon` (used by the install script) |
| `docs/CONTROLS.md` | other camera controls (privacy via gimbal, gestures) probed on the Link 2 Pro |
| `cmd/mkdemo` | draws the README's demonstration, `docs/images/punchline-demo.gif` (run by `scripts/record-demo.sh`) |
| `internal/midi` | MIDI input (macOS CoreMIDI via CGo) and message decoding; groundwork for MIDI triggers, see [MIDI.md](MIDI.md) |
| `internal/app` | application core: selection, reconnection, zoom dispatch, hotkeys, rebinding |
| `internal/camera` | the camera interface; `mock`, `uvcadapter`, `powerconf`, `streamcam`, `insta360` implement it |
| `internal/uvc` | native UVC zoom access (Windows: DirectShow `IAMCameraControl`, pure Go; macOS: IOKit USB class requests via CGo) |
| `internal/zoom` | magnification ↔ raw value mapping |
| `internal/hotkey` | key names, actions, binding validation |
| `internal/settings` | settings file: defaults, validation, atomic save |
| `internal/desktop` | tray/menu bar, hotkey registration, key capture, startup; the only GUI/OS shell code (Windows: Win32 in pure Go; macOS: Cocoa + Carbon hot keys via CGo) |
| `internal/icon` | tray icon drawn into a pixel buffer |
| `internal/eventlog` | capped local log |
| `internal/repocheck` | enforces package boundaries, no network imports, typography and naming |
| `scripts/windows`, `scripts/macos` | install / startup / uninstall |

Each camera model defines its own actions: a halfway level (`HalfwayMagnification`),
AI tracking (`Tracking`) and gestures (`Gestures`, both vendor controls) are offered
only where the model has them.

All three cameras are zoomed through standard UVC. The Insta360 Link 2 Pro adds its
vendor controls, without its SDK.

## Phases

| Phase | Status |
|---|---|
| 1. UVC proof of concept | Windows done. Validated on the PowerConf C200 (raw 100 to 400), including control while a second process holds the device. To do: confirm the C200's visible levels and true maximum magnification with `uvcprobe -sweep`. macOS backend written (IOKit, `internal/uvc/uvc_darwin.go`); builds and `uvcprobe` runs, but not yet tried with a camera attached. |
| 2. Shared core | Done: interfaces, mapping, mock adapter, settings, hotkey model, core with unit tests |
| 3. Desktop integration | Windows done (tray, menu, hotkeys, rebinding, enable/disable, startup toggle, single instance, logging). macOS done (menu bar, Carbon hotkeys, capture panel, LaunchAgent toggle, single instance, USB notifications); no permissions needed. Hands-on checks pending. |
| 4. Insta360 Link 2 Pro | Adapter added (`internal/camera/insta360`), standard UVC, no SDK or native dependency. Probed on macOS: USB 2e1a:4c06, zoom 100 to 400 step 1, every value accepted and read back, command < 1 ms. One readback straight after a set returned kIOReturnAborted; reads now retry once. No USB serial number: ID is `insta360:2e1a:4c06` while it is the only one connected (port added only when two are). Sweep checked visually: smooth zoom across the range, 400 = 4×. To do: test while Teams/Discord streams; test on Windows. |
| 5. Deployment | Windows and macOS scripts done and tested for idempotency (install twice, startup toggles twice, uninstall twice, reinstall). macOS: login launch from the LaunchAgent still to be confirmed by logging out and back in. |
| 6. Cross-platform validation | Pending; checklist in [TESTING.md](../TESTING.md) |

## Still to verify on hardware (Windows)

- PowerConf C200: where the image visibly changes across 100 to 400, and whether 400 really is 4×; behaviour while Teams/Discord stream.
- Disconnect/reconnect during a call.
- Whether Teams or Discord themselves reset the zoom when they start the stream.

## macOS

- **Camera:** `internal/uvc/uvc_darwin.go`. Finds `IOUSBHostDevice`s with a Video Control interface from registry properties (no I/O to unrelated devices), reads the configuration descriptor to get the VC interface number, camera terminal ID and whether it advertises absolute zoom (`desc.go`, unit tested), then sends UVC class requests (GET_MIN/MAX/RES/DEF/CUR, SET_CUR on `CT_ZOOM_ABSOLUTE_CONTROL`) on the default pipe with `IOUSBDeviceInterface182::DeviceRequestTO` (1 s timeout). No `USBDeviceOpen`, as in nf/logicam. The legacy IOUSBLib API is still in the macOS 27 SDK, not marked deprecated. CGo, system frameworks only. Verified with the Link 2 Pro. No camera (TCC) permission is involved because no video is opened. To verify: control while Teams/Discord streams; the C200 on macOS.
- **Menu bar (done):** `NSStatusItem` + `NSMenu` rebuilt from `desktop.BuildMenu` each time it opens, so the menu matches Windows. Objective-C in `shell_darwin.m` (ARC), Go in `shell_darwin.go`. Accessory activation policy: no Dock icon even when run unbundled. Notices that Windows shows as balloons appear as a line in the menu until the next menu action, and rebind results appear in the capture panel. Work queued for the main thread uses `CFRunLoopPerformBlock` in the common modes so it still runs while the menu is open.
- **Hotkeys (done): Carbon `RegisterEventHotKey`**, no modifiers, `kEventHotKeyExclusive`. Needs **no permission** (no Input Monitoring, no Accessibility) and consumes the key, like `RegisterHotKey` on Windows. A key held exclusively by another app (`eventHotKeyExistsErr`) is reported as unavailable. Register new before releasing old.
- **Rebinding (done):** a temporary panel ("Press the new key…") is activated and an `NSEvent` local monitor takes the next key down and swallows it, also with no permission. Esc, closing the panel, clicking away, or 15 s cancel. A key that is currently bound is consumed by its hot key first, so the hot key handler feeds it to the capture.
- **Keys:** macOS has no virtual key codes beyond F20, so F21 to F24 are refused as "not available on macOS". Print Screen / Scroll Lock / Pause (which arrive as F13 to F15) and volume/media keys (system-defined events) are refused too. Every other key in `hotkey.Supported` is mapped (`keys_darwin.go`, test checks coverage).
- **Single instance (done):** `flock` on `~/Library/Application Support/Punchline/punchline.lock`, which holds the PID. A second launch sends SIGUSR1 (the running instance opens its menu); `punchline -quit` sends SIGTERM, which shuts down cleanly (unregister, release camera, remove the menu bar item). Signals instead of distributed notifications, which proved unreliable from a sandboxed shell.
- **Device changes (done):** IOKit first-match / terminated notifications for `IOUSBHostDevice`, debounced 700 ms, plus the 10 s fallback poll.
- **Start at login (done in app):** LaunchAgent `~/Library/LaunchAgents/com.thescottbot.punchline.plist` (`RunAtLoad`, `ProcessType Interactive`, `LimitLoadToSessionType Aqua`). The menu toggle writes / deletes it and never boots out the running job. Refused from temporary builds (`$TMPDIR`, `/tmp`, `go-build`).
- **Logout / restart:** `applicationShouldTerminate:` runs the same shutdown.
- **Bundle (done, `scripts/macos/punchline.sh`):** `~/Applications/Punchline.app` (the script removes a bundle left under the old name), built into a temporary folder, ad-hoc signed, then swapped in after the running instance quits. `LSUIElement`, bundle ID `com.thescottbot.punchline`, arm64 only. With no TCC permissions in use, ad-hoc signing's changing code identity doesn't matter. App icon: `cmd/mkicon` draws the menu bar magnifier (armed style) inset in Apple's icon grid (824 px tile on a 1024 canvas) via `icon.AppIcon`, and the script turns it into `Contents/Resources/AppIcon.icns` with `iconutil` (`CFBundleIconFile`). One drawing, two uses.
- **Uninstall (done):** `punchline -quit` (forced after 5 s); remove the plist; `launchctl bootout` the job if loaded; remove the bundle and `~/Library/Application Support/Punchline` (kept with `--keep-settings`). No `tccutil` step needed. `disable-startup` only removes the plist and never boots out the job, which would kill the running app. A test checks that the script's plist matches the app's byte for byte.
- **Login Items:** switching the item off in System Settings leaves the plist in place. `SMAppService statusForLegacyURL:` reports that without admin rights, so the menu, and the script through `punchline -login-status`, show it as off. Choosing the entry then opens Login Items.

### Still to verify on macOS

- Hotkeys while Teams / Discord has focus and is streaming.
- Whether a VIA/QMK macro pad's F13 to F20 register as expected (they should; F21 to F24 can't).
- Unplug / replug of the camera while running.
- Start at login: log out and back in after installing.
