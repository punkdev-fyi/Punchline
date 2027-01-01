# Setting up

The short version is in the [README](../README.md). This holds every script option,
what each script changes, and why no permission is needed. Both scripts need Go 1.27
or later to build from source, and no administrator rights.

## Windows

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1                         # build, install, start at login, launch
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action DisableStartup
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action EnableStartup
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action Status
powershell -ExecutionPolicy Bypass -File scripts\windows\punchline.ps1 -Action Uninstall       # add -KeepSettings to keep settings
```

`-FromExe path\to\punchline.exe` installs a prebuilt binary; `-Arch arm64`
cross-builds. The program goes to `%LOCALAPPDATA%\Programs\Punchline`; start at
login is the per-user `Run` registry value. The script header lists every
change made to the system, and `Uninstall` reverses all of them.

Windows 11 puts new tray icons in the overflow (^) area at first; drag Punchline's
onto the taskbar to keep it visible.

## macOS

The Xcode command line tools are needed too (`xcode-select --install`).

```bash
scripts/macos/punchline.sh                     # build, install, start at login, launch
scripts/macos/punchline.sh disable-startup
scripts/macos/punchline.sh enable-startup
scripts/macos/punchline.sh status
scripts/macos/punchline.sh uninstall           # add --keep-settings to keep settings
```

`--from-app path/to/Punchline.app` installs a prebuilt bundle;
`--no-launch` and `--no-startup` skip those steps. The app goes to
`~/Applications/Punchline.app` (ad-hoc signed, no Dock icon; find it with
Spotlight or in your home folder's Applications); start
at login is the LaunchAgent `~/Library/LaunchAgents/com.thescottbot.punchline.plist`,
the same file the menu's Start at Login toggle manages. The script header lists
every change made to the system, and `uninstall` reverses all of them.

**Permissions: none.** Hotkeys use Carbon hot keys (no Input Monitoring or
Accessibility), and zoom uses USB control requests (no Camera permission, since
no video is opened). macOS shows a "Background item added" notice when start at
login is first enabled. The item is listed under System Settings > General >
Login Items & Extensions; switching it off there stops it starting at login,
and the menu and `status` then say so.

No native libraries are bundled: the app links only to macOS system frameworks
(Cocoa, Carbon, IOKit, CoreMIDI, ServiceManagement), and the Insta360 SDK isn't needed.
