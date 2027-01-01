// Package app is the application core: camera selection and reconnection,
// zoom dispatch, hotkey enable/disable and rebinding, and persistence. It
// depends only on interfaces; the desktop shell drives it and supplies the
// OS hotkey registrar.
//
// Threading: Press, SetEnabled, BeginRebind, CompleteRebind, CancelRebind,
// SelectCamera, Start and Shutdown are called from the desktop's UI thread
// (so Registrar calls happen there). Camera discovery and connection run on
// a monitor goroutine; zoom commands run on a per-device worker goroutine.
// Snapshot may be called from anywhere.
package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/thescottbot/punchline/internal/camera"
	"github.com/thescottbot/punchline/internal/hotkey"
	"github.com/thescottbot/punchline/internal/settings"
	"github.com/thescottbot/punchline/internal/zoom"
)

// Registrar registers system-wide hotkeys. The core calls it only from
// Start, Shutdown, SetEnabled, CompleteRebind and SyncHotkeys, which the
// desktop shell calls on its UI thread.
type Registrar interface {
	// Register binds key to action, replacing any existing registration for
	// action. On error the previous registration must remain in effect.
	Register(action hotkey.Action, key hotkey.Key) error
	// Unregister removes action's registration, if any.
	Unregister(action hotkey.Action)
}

// Store persists settings.
type Store interface {
	Save(settings.Settings) error
}

// Status is the camera connection state.
type Status int

const (
	StatusSearching    Status = iota // before the first scan
	StatusNoCamera                   // no supported camera connected
	StatusSelectCamera               // several cameras, none chosen
	StatusWaiting                    // chosen camera not connected
	StatusConnecting
	StatusConnected
	StatusError
)

func (status Status) String() string {
	return [...]string{"Searching", "No supported camera", "Select a camera", "Disconnected", "Connecting", "Connected", "Error"}[status]
}

// Options configures a Core.
type Options struct {
	Adapters  []camera.Adapter
	Registrar Registrar
	Store     Store
	Settings  settings.Settings
	Logger    *log.Logger
	// OnChange is called (from any goroutine) after visible state changes.
	// The shell must respond by calling SyncHotkeys on its UI thread, then
	// refreshing its display.
	OnChange func()
	// PollInterval is the fallback rescan period; 0 disables polling.
	PollInterval time.Duration
	// RetryDelay is the pause before reopening a camera that failed a command.
	// It doubles with each failure in a row, up to ten times this; 0 means a
	// second.
	RetryDelay time.Duration
	// Unsupported names connected cameras that no adapter supports; optional.
	Unsupported func() []string
}

// CameraEntry is a camera shown in the menu.
type CameraEntry struct {
	Info     camera.DeviceInfo
	Present  bool
	Selected bool
}

// ActionEntry is one action the selected camera offers.
type ActionEntry struct {
	Action hotkey.Action
	// Magnification is the zoom level the action selects; 0 for actions
	// that aren't zoom levels (Tracking), or when the camera has never been
	// seen (its range is unknown).
	Magnification float64
}

// Snapshot is a consistent view of state for the UI.
type Snapshot struct {
	Cameras       []CameraEntry
	Selected      camera.DeviceInfo
	HasSelection  bool
	Status        Status
	Detail        string
	Bindings      hotkey.Bindings
	Enabled       bool
	Rebinding     bool
	RebindAction  hotkey.Action
	HotkeyProblem string
	// SaveProblem says why the latest settings are not on disk; "" when they are.
	SaveProblem string
	// Actions lists the selected camera's actions in menu order: Normal and
	// Close-Up always, Halfway and Tracking when the camera's model has them.
	Actions []ActionEntry
	// Unsupported names connected cameras that are not supported.
	Unsupported []string
}

// Core is the application core.
type Core struct {
	options Options
	log     *log.Logger

	mutex         sync.Mutex
	settings      settings.Settings
	known         map[camera.DeviceID]camera.DeviceInfo
	present       []camera.DeviceInfo
	connected     *connection
	status        Status
	detail        string
	lastScanErr   string
	rebinding     bool
	rebindAction  hotkey.Action
	hotkeyProblem string
	saveProblem   string
	unsupported   []string
	// needsChoice: the chosen camera could be any of several identical ones.
	needsChoice bool
	// failures counts camera commands that failed in a row. Retries wait
	// longer each time, and only the first is logged.
	failures int

	// registrationMutex guards registered and lastSync. Held across Registrar calls,
	// which all happen on the shell's UI thread.
	registrationMutex sync.Mutex
	registered        map[hotkey.Action]hotkey.Key
	lastSync          string

	scanMutex       sync.Mutex
	rescanRequested chan struct{}
	stop            chan struct{}
	done            chan struct{}
	started         bool
	stopOnce        sync.Once
}

// New returns a Core. Call Start to begin.
func New(options Options) *Core {
	logger := options.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	updated := options.Settings.Clone()
	if updated.Bindings().Validate() != nil {
		updated = updated.WithBindings(hotkey.DefaultBindings())
	}
	return &Core{
		options:         options,
		log:             logger,
		settings:        updated,
		registered:      map[hotkey.Action]hotkey.Key{},
		known:           map[camera.DeviceID]camera.DeviceInfo{},
		rescanRequested: make(chan struct{}, 1),
		stop:            make(chan struct{}),
		done:            make(chan struct{}),
	}
}

// Start registers hotkeys (if enabled) and starts camera monitoring.
// It returns hotkey registration problems; the app keeps running regardless.
func (core *Core) Start() error {
	err := core.syncHotkeys(true)
	core.mutex.Lock()
	core.started = true
	core.mutex.Unlock()
	go core.monitor()
	return err
}

// Shutdown stops monitoring, unregisters hotkeys and releases the camera.
func (core *Core) Shutdown() {
	core.stopOnce.Do(func() {
		core.mutex.Lock()
		started := core.started
		core.mutex.Unlock()
		close(core.stop)
		if started {
			<-core.done
		}
		core.registrationMutex.Lock()
		for action := range core.registered {
			core.options.Registrar.Unregister(action)
			delete(core.registered, action)
		}
		core.lastSync = "stopped"
		core.registrationMutex.Unlock()
		core.scanMutex.Lock()
		core.mutex.Lock()
		link := core.connected
		core.connected = nil
		core.mutex.Unlock()
		if link != nil {
			link.close()
		}
		core.scanMutex.Unlock()
		core.log.Printf("shutdown complete")
	})
}

// Settings returns a copy of the current settings.
func (core *Core) Settings() settings.Settings {
	core.mutex.Lock()
	defer core.mutex.Unlock()
	return core.settings.Clone()
}

// Snapshot returns the state for display.
func (core *Core) Snapshot() Snapshot {
	core.mutex.Lock()
	defer core.mutex.Unlock()
	snapshot := Snapshot{
		Status:        core.status,
		Detail:        core.detail,
		Bindings:      core.settings.Bindings(),
		Enabled:       core.settings.HotkeysEnabled,
		Rebinding:     core.rebinding,
		RebindAction:  core.rebindAction,
		HotkeyProblem: core.hotkeyProblem,
		SaveProblem:   core.saveProblem,
		Unsupported:   core.unsupported,
	}
	preferred := camera.DeviceID(core.settings.PreferredCamera)
	seen := false
	for _, found := range core.present {
		entry := CameraEntry{Info: found, Present: true, Selected: found.ID == preferred}
		seen = seen || entry.Selected
		snapshot.Cameras = append(snapshot.Cameras, entry)
	}
	if preferred != "" {
		info, ok := core.known[preferred]
		if !ok {
			info = camera.DeviceInfo{ID: preferred, Name: "Saved camera"}
		}
		snapshot.Selected, snapshot.HasSelection = info, true
		if !seen && !core.needsChoice {
			snapshot.Cameras = append(snapshot.Cameras, CameraEntry{Info: info, Selected: true})
		}
	}
	capability := core.selectedZoomLocked()
	for _, action := range core.offeredLocked(capability) {
		offered := ActionEntry{Action: action}
		if capability.MaxMagnification > 0 && action.IsZoom() {
			offered.Magnification = core.targetFor(action, preferred, capability)
		}
		snapshot.Actions = append(snapshot.Actions, offered)
	}
	return snapshot
}

// selectedZoomLocked is the selected camera's zoom capability: from the open
// device, else from discovery, else zero (never seen).
func (core *Core) selectedZoomLocked() camera.ZoomCapability {
	preferred := camera.DeviceID(core.settings.PreferredCamera)
	if core.connected != nil && core.connected.id == preferred {
		return core.connected.cap
	}
	return core.known[preferred].Zoom
}

// offeredLocked lists the actions a camera with this capability offers.
func (core *Core) offeredLocked(capability camera.ZoomCapability) []hotkey.Action {
	offered := make([]hotkey.Action, 0, len(hotkey.Actions))
	for _, action := range hotkey.Actions {
		if core.offers(capability, action) {
			offered = append(offered, action)
		}
	}
	return offered
}

// offers reports whether a camera with this capability offers the action.
func (core *Core) offers(capability camera.ZoomCapability, action hotkey.Action) bool {
	switch action {
	case hotkey.Halfway:
		return capability.HalfwayMagnification > 0
	case hotkey.Tracking:
		return capability.Tracking
	case hotkey.Gestures:
		return capability.Gestures
	}
	return true
}

// SyncHotkeys registers exactly the hotkeys the selected camera offers
// (none while disabled or rebinding). Call it on the UI thread whenever
// OnChange fires; it does nothing when nothing relevant changed, so a key
// that failed to register is not retried until the bindings, the camera's
// levels or the enabled state change.
func (core *Core) SyncHotkeys() { core.syncHotkeys(false) }

func (core *Core) syncHotkeys(force bool) error {
	core.mutex.Lock()
	if core.rebinding {
		core.mutex.Unlock()
		return nil
	}
	bindings := core.settings.Bindings()
	want := map[hotkey.Action]bool{}
	if core.settings.HotkeysEnabled {
		for _, action := range core.offeredLocked(core.selectedZoomLocked()) {
			// MIDI-bound actions need no OS hot key.
			want[action] = !bindings.Get(action).IsMIDI()
		}
	}
	core.mutex.Unlock()

	signature := fmt.Sprint(bindings, want)
	core.registrationMutex.Lock()
	if core.lastSync == "stopped" || (!force && signature == core.lastSync) {
		core.registrationMutex.Unlock()
		return nil
	}
	core.lastSync = signature
	var failures []error
	for _, action := range hotkey.Actions {
		key, had := core.registered[action]
		switch {
		case want[action] && (!had || key != bindings.Get(action)):
			if err := core.options.Registrar.Register(action, bindings.Get(action)); err != nil {
				failures = append(failures, fmt.Errorf("%s (%s): %w", action, bindings.Get(action), err))
			} else {
				core.registered[action] = bindings.Get(action)
			}
		case !want[action] && had:
			core.options.Registrar.Unregister(action)
			delete(core.registered, action)
		}
	}
	core.registrationMutex.Unlock()

	err := errors.Join(failures...)
	problem := ""
	if err != nil {
		problem = err.Error()
		core.log.Printf("hotkey registration: %v", err)
	}
	core.mutex.Lock()
	changed := core.hotkeyProblem != problem
	core.hotkeyProblem = problem
	core.mutex.Unlock()
	if changed && !force {
		core.notify()
	}
	return err
}

// TriggerRescan asks the monitor to rescan soon (e.g. on a device change).
func (core *Core) TriggerRescan() {
	select {
	case core.rescanRequested <- struct{}{}:
	default:
	}
}

func (core *Core) monitor() {
	defer close(core.done)
	var tick <-chan time.Time
	if core.options.PollInterval > 0 {
		ticker := time.NewTicker(core.options.PollInterval)
		defer ticker.Stop()
		tick = ticker.C
	}
	core.Rescan()
	for {
		select {
		case <-core.stop:
			return
		case <-core.rescanRequested:
			core.Rescan()
		case <-tick:
			core.Rescan()
		}
	}
}

// Press applies an action's zoom. It never blocks on the camera: the command
// is queued and supersedes any not-yet-sent command.
func (core *Core) Press(action hotkey.Action) {
	pressedAt := time.Now()
	core.mutex.Lock()
	if !core.settings.HotkeysEnabled || core.rebinding {
		core.mutex.Unlock()
		return
	}
	link := core.connected
	if link == nil {
		status := core.status
		core.mutex.Unlock()
		core.log.Printf("%s pressed: no camera (%s)", action, status)
		return
	}
	if action == hotkey.Halfway && link.cap.HalfwayMagnification == 0 {
		core.mutex.Unlock()
		core.log.Printf("%s pressed: %s has no halfway level", action, link.info.Name)
		return
	}
	if !action.IsZoom() {
		offered := core.offers(link.cap, action)
		core.mutex.Unlock()
		if !offered {
			core.log.Printf("%s pressed: not supported by %s", action, link.info.Name)
			return
		}
		link.submit(request{action: action, pressedAt: pressedAt})
		return
	}
	magnification := core.targetLocked(action, link)
	core.mutex.Unlock()
	link.submit(request{action: action, magnification: magnification, pressedAt: pressedAt})
}

// PressBinding presses the action bound to key, for bindings that arrive
// without an OS hot key (MIDI triggers). Safe from any goroutine and never
// blocks on the camera. It reports whether an action is bound to it.
func (core *Core) PressBinding(key hotkey.Key) bool {
	core.mutex.Lock()
	bindings := core.settings.Bindings()
	core.mutex.Unlock()
	for _, action := range hotkey.Actions {
		if bindings.Get(action) == key {
			core.Press(action)
			return true
		}
	}
	return false
}

// Rebinding reports whether a rebind is in progress. Safe from any goroutine.
func (core *Core) Rebinding() bool {
	core.mutex.Lock()
	defer core.mutex.Unlock()
	return core.rebinding
}

// Target returns the magnification an action selects on the current camera.
func (core *Core) Target(action hotkey.Action) (float64, bool) {
	core.mutex.Lock()
	defer core.mutex.Unlock()
	if core.connected == nil {
		return 0, false
	}
	return core.targetLocked(action, core.connected), true
}

func (core *Core) targetLocked(action hotkey.Action, link *connection) float64 {
	return core.targetFor(action, link.id, link.cap)
}

// targetFor resolves an action's magnification for camera id: per-camera
// override, else the global setting, else the camera's own level.
func (core *Core) targetFor(action hotkey.Action, id camera.DeviceID, capability camera.ZoomCapability) float64 {
	override, overridden := core.settings.CameraZoom[string(id)]
	if !overridden { // written for the camera without naming its port
		override = core.settings.CameraZoom[string(id.WithoutPort())]
	}
	maxMagnification := capability.MaxMagnification
	var magnification float64
	switch action {
	case hotkey.Halfway:
		magnification = core.settings.HalfwayZoom
		if override.Halfway > 0 {
			magnification = override.Halfway
		}
		if magnification == 0 {
			magnification = capability.HalfwayMagnification
		}
		if magnification == 0 {
			magnification = 1
		}
	case hotkey.CloseUp:
		magnification = core.settings.CloseUpZoom
		if override.CloseUp > 0 {
			magnification = override.CloseUp
		}
		if magnification == 0 {
			magnification = maxMagnification
		}
	default:
		magnification = core.settings.NormalZoom
		if override.Normal > 0 {
			magnification = override.Normal
		}
	}
	return zoom.Clamp(magnification, maxMagnification)
}

// SelectCamera makes id the preferred camera and connects to it.
func (core *Core) SelectCamera(id camera.DeviceID) {
	core.mutex.Lock()
	if core.settings.PreferredCamera == string(id) {
		core.mutex.Unlock()
		return
	}
	core.settings.PreferredCamera = string(id)
	updated := core.settings.Clone()
	core.mutex.Unlock()
	core.log.Printf("camera selected: %s", id)
	core.save(updated)
	core.notify()
	core.TriggerRescan()
}

// SetEnabled enables or disables both hotkeys and persists the choice.
func (core *Core) SetEnabled(on bool) error {
	core.mutex.Lock()
	core.settings.HotkeysEnabled = on
	updated := core.settings.Clone()
	core.mutex.Unlock()
	err := core.syncHotkeys(true)
	core.log.Printf("hotkeys enabled=%v", on)
	core.save(updated)
	core.notify()
	return err
}

// BeginRebind enters rebinding for a. Presses are ignored until it ends.
func (core *Core) BeginRebind(action hotkey.Action) {
	core.mutex.Lock()
	core.rebinding, core.rebindAction = true, action
	core.mutex.Unlock()
	core.notify()
}

// CancelRebind leaves rebinding without changes.
func (core *Core) CancelRebind() {
	core.mutex.Lock()
	core.rebinding = false
	core.mutex.Unlock()
	core.notify()
}

// CompleteRebind binds the action being rebound to key. The binding is
// validated, registered (or, while hotkeys are disabled, test-registered)
// and persisted only after registration succeeds. On any error the previous
// binding stays in effect. Rebinding ends either way.
func (core *Core) CompleteRebind(key hotkey.Key) error {
	core.mutex.Lock()
	if !core.rebinding {
		core.mutex.Unlock()
		return errors.New("not rebinding")
	}
	action := core.rebindAction
	bindings := core.settings.Bindings()
	enabled := core.settings.HotkeysEnabled
	core.rebinding = false
	core.mutex.Unlock()
	defer core.notify()

	if err := hotkey.CheckRebind(bindings, action, key); err != nil {
		core.log.Printf("rebind %s rejected: %v", action, err)
		return err
	}
	if bindings.Get(action) == key {
		return core.registerAgain(action, key, enabled)
	}
	core.registrationMutex.Lock()
	if key.IsMIDI() {
		// A MIDI trigger needs no registration; release the action's key.
		if _, had := core.registered[action]; had {
			core.options.Registrar.Unregister(action)
			delete(core.registered, action)
		}
		core.registrationMutex.Unlock()
		core.mutex.Lock()
		core.settings = core.settings.WithBindings(bindings.With(action, key))
		updated := core.settings.Clone()
		core.mutex.Unlock()
		core.log.Printf("rebound %s: %s -> %s", action, bindings.Get(action), key)
		core.save(updated)
		return nil
	}
	if err := core.options.Registrar.Register(action, key); err != nil {
		core.registrationMutex.Unlock()
		core.log.Printf("rebind %s to %s failed: %v", action, key, err)
		return fmt.Errorf("%s: %w", key, err)
	}
	core.registered[action] = key
	core.mutex.Lock()
	offered := false
	for _, other := range core.offeredLocked(core.selectedZoomLocked()) {
		offered = offered || other == action
	}
	core.mutex.Unlock()
	if !enabled || !offered {
		// Registration was only a test that the key is free.
		core.options.Registrar.Unregister(action)
		delete(core.registered, action)
	}
	core.registrationMutex.Unlock()
	core.mutex.Lock()
	core.settings = core.settings.WithBindings(bindings.With(action, key))
	updated := core.settings.Clone()
	core.mutex.Unlock()
	core.log.Printf("rebound %s: %s -> %s", action, bindings.Get(action), key)
	core.save(updated)
	return nil
}

// registerAgain handles rebinding an action to the key it already has: the key
// may have been taken by another application when it was first tried.
func (core *Core) registerAgain(action hotkey.Action, key hotkey.Key, enabled bool) error {
	core.syncHotkeys(true)
	core.mutex.Lock()
	offered := core.offers(core.selectedZoomLocked(), action)
	core.mutex.Unlock()
	core.registrationMutex.Lock()
	_, registered := core.registered[action]
	core.registrationMutex.Unlock()
	if enabled && offered && !key.IsMIDI() && !registered {
		return fmt.Errorf("%s: %w", key, hotkey.ErrUnavailable)
	}
	return nil
}

func (core *Core) save(updated settings.Settings) {
	if core.options.Store == nil {
		return
	}
	problem := ""
	if err := core.options.Store.Save(updated); err != nil {
		core.log.Printf("saving settings: %v", err)
		problem = err.Error()
	}
	core.mutex.Lock()
	changed := core.saveProblem != problem
	core.saveProblem = problem
	core.mutex.Unlock()
	if changed {
		core.notify()
	}
}

func (core *Core) notify() {
	if core.options.OnChange != nil {
		core.options.OnChange()
	}
}

func findInfo(list []camera.DeviceInfo, id camera.DeviceID) (camera.DeviceInfo, bool) {
	for _, info := range list {
		if info.ID == id {
			return info, true
		}
	}
	return camera.DeviceInfo{}, false
}

// chosenLocked finds the chosen camera among those connected. A camera with no
// serial number changes ID when an identical one comes or goes, so the one in use
// is followed by its attachment, and one alone again by the port it was chosen in.
func (core *Core) chosenLocked(found []camera.DeviceInfo, chosen camera.DeviceID) (camera.DeviceInfo, bool) {
	if core.connected != nil && core.connected.id == chosen && core.connected.info.Attachment != "" {
		for _, info := range found {
			if info.Adapter == core.connected.info.Adapter && info.Attachment == core.connected.info.Attachment {
				return info, true
			}
		}
	}
	if info, connected := findInfo(found, chosen); connected {
		return info, true
	}
	for _, info := range found {
		if info.PortID != "" && info.PortID == chosen {
			return info, true
		}
	}
	return camera.DeviceInfo{}, false
}

// anyCouldBe reports whether the chosen camera, remembered without a port, could
// be any of several identical ones.
func anyCouldBe(found []camera.DeviceInfo, chosen camera.DeviceID) bool {
	for _, info := range found {
		if info.ID != chosen && info.PortID != "" && info.PortID.WithoutPort() == chosen {
			return true
		}
	}
	return false
}

// Rescan discovers cameras and reconciles the connection. It never switches
// away from a chosen camera that is merely disconnected.
func (core *Core) Rescan() {
	core.scanMutex.Lock()
	defer core.scanMutex.Unlock()

	var found []camera.DeviceInfo
	var scanErrs []error
	adapters := map[string]camera.Adapter{}
	for _, adapter := range core.options.Adapters {
		adapters[adapter.Name()] = adapter
		infos, err := adapter.Discover()
		if err != nil {
			scanErrs = append(scanErrs, fmt.Errorf("%s: %w", adapter.Name(), err))
			continue
		}
		found = append(found, infos...)
	}
	scanErr := errors.Join(scanErrs...)
	var unsupported []string
	if core.options.Unsupported != nil {
		unsupported = core.options.Unsupported()
	}

	core.mutex.Lock()
	unsupportedChanged := !slices.Equal(unsupported, core.unsupported)
	if unsupportedChanged && len(unsupported) > 0 {
		core.log.Printf("cameras not supported: %q", unsupported)
	}
	core.unsupported = unsupported
	if problem := fmt.Sprint(scanErr); scanErr != nil && problem != core.lastScanErr {
		core.log.Printf("camera discovery: %v", scanErr)
		core.lastScanErr = problem
	} else if scanErr == nil {
		core.lastScanErr = ""
	}
	core.present = found
	for _, info := range found {
		core.known[info.ID] = info
	}
	preferred := camera.DeviceID(core.settings.PreferredCamera)
	var save *settings.Settings
	if preferred == "" && len(found) == 1 {
		preferred = found[0].ID
		core.settings.PreferredCamera = string(preferred)
		updated := core.settings.Clone()
		save = &updated
		core.log.Printf("auto-selected only camera: %s (%s)", found[0].Name, preferred)
	}
	target, haveTarget := core.chosenLocked(found, preferred)
	core.needsChoice = !haveTarget && anyCouldBe(found, preferred)
	if haveTarget && target.ID != preferred {
		// The same camera, whose ID changed as an identical one came or went.
		if core.connected != nil && core.connected.id == preferred {
			core.connected.id = target.ID
		}
		preferred = target.ID
		core.settings.PreferredCamera = string(preferred)
		updated := core.settings.Clone()
		save = &updated
		core.log.Printf("%s is now identified as %s", target.Name, preferred)
	}

	var toClose *connection
	if core.connected != nil && (!haveTarget || core.connected.id != target.ID || core.connected.info.Attachment != target.Attachment || core.connected.failed.Load()) {
		toClose = core.connected
		core.connected = nil
	}
	needOpen := haveTarget && core.connected == nil
	previousStatus := core.status
	switch {
	case core.connected != nil:
	case needOpen:
		core.status, core.detail = StatusConnecting, ""
	case scanErr != nil && len(found) == 0:
		core.status, core.detail = StatusError, scanErr.Error()
	case preferred != "" && !core.needsChoice:
		core.status, core.detail = StatusWaiting, ""
	case len(found) == 0:
		core.status, core.detail = StatusNoCamera, ""
	default:
		core.status, core.detail = StatusSelectCamera, ""
	}
	changed := previousStatus != core.status || unsupportedChanged
	core.mutex.Unlock()

	if save != nil {
		core.save(*save)
	}
	if toClose != nil {
		toClose.close()
		if !core.retrying() {
			core.log.Printf("camera released: %s", toClose.info.Name)
		}
	}
	if needOpen {
		core.connect(adapters[target.Adapter], target)
		changed = true
	}
	if changed || save != nil {
		core.notify()
	}
}

func (core *Core) connect(adapter camera.Adapter, info camera.DeviceInfo) {
	var device camera.Device
	err := fmt.Errorf("adapter %q not available", info.Adapter)
	if adapter != nil {
		device, err = adapter.Open(info.ID)
	}
	core.mutex.Lock()
	if err != nil {
		problem := err.Error()
		if core.status != StatusError || core.detail != problem {
			core.log.Printf("connecting %s: %v", info.Name, err)
		}
		core.status, core.detail = StatusError, problem
		core.mutex.Unlock()
		return
	}
	if core.settings.PreferredCamera != string(info.ID) {
		core.mutex.Unlock()
		device.Close()
		return
	}
	link := newConnection(core, device)
	core.connected = link
	core.status, core.detail = StatusConnected, ""
	magnification := core.targetLocked(hotkey.Normal, link)
	retrying := core.failures > 0
	core.mutex.Unlock()
	if !retrying {
		core.log.Printf("camera connected: %s; %s", info.Name, link.cap.Description)
	}
	// Start from a known state: normal framing.
	link.submit(request{action: hotkey.Normal, magnification: magnification, pressedAt: time.Now(), quiet: true})
}

func (core *Core) deviceFailed(link *connection, err error) {
	core.mutex.Lock()
	if core.connected != link {
		core.mutex.Unlock()
		return
	}
	link.failed.Store(true)
	core.status, core.detail = StatusError, err.Error()
	core.failures++
	failures := core.failures
	core.mutex.Unlock()
	pause := core.retryPause(failures)
	if failures == 1 {
		core.log.Printf("%s: %v; trying again in %v, then less often", link.info.Name, err, pause)
	}
	core.notify()
	// A camera that opens but refuses commands would otherwise be reopened as
	// fast as it can fail. Plugging one in still rescans at once.
	time.AfterFunc(pause, core.TriggerRescan)
}

// retryPause is the wait after the given number of failures in a row.
func (core *Core) retryPause(failures int) time.Duration {
	first := core.options.RetryDelay
	if first <= 0 {
		first = time.Second
	}
	longest := 10 * first
	pause := first
	for ; failures > 1 && pause < longest; failures-- {
		pause *= 2
	}
	return min(pause, longest)
}

func (core *Core) retrying() bool {
	core.mutex.Lock()
	defer core.mutex.Unlock()
	return core.failures > 0
}

// deviceWorked ends a run of failures.
func (core *Core) deviceWorked(link *connection) {
	core.mutex.Lock()
	recovered := core.failures > 0
	core.failures = 0
	core.mutex.Unlock()
	if recovered {
		core.log.Printf("%s: working again", link.info.Name)
	}
}

type request struct {
	action        hotkey.Action
	magnification float64 // zoom actions
	pressedAt     time.Time
	quiet         bool
}

// connection owns an open device and a worker that applies the most recent
// request of each kind. Zoom has one slot and each camera feature (tracking,
// gestures) has its own: a newer request supersedes an unsent one of the
// same kind (never queued), but one kind never cancels another.
type connection struct {
	core     *Core
	info     camera.DeviceInfo // as opened
	id       camera.DeviceID   // as identified now; guarded by Core.mu
	device   camera.Device
	cap      camera.ZoomCapability
	mutex    sync.Mutex
	zoom     *request                   // pending zoom
	features map[hotkey.Action]*request // pending feature toggles
	wake     chan struct{}
	quit     chan struct{}
	done     chan struct{}
	failed   atomic.Bool
	once     sync.Once
}

func newConnection(core *Core, device camera.Device) *connection {
	link := &connection{
		core:     core,
		info:     device.Info(),
		id:       device.Info().ID,
		device:   device,
		cap:      device.Capability(),
		features: map[hotkey.Action]*request{},
		wake:     make(chan struct{}, 1),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go link.work()
	return link
}

func (link *connection) submit(wanted request) {
	link.mutex.Lock()
	var old *request
	if wanted.action.IsZoom() {
		old, link.zoom = link.zoom, &wanted
	} else {
		old, link.features[wanted.action] = link.features[wanted.action], &wanted
	}
	if old != nil {
		link.core.log.Printf("%s superseded by %s", old.action, wanted.action)
	}
	link.mutex.Unlock()
	select {
	case link.wake <- struct{}{}:
	default: // the worker is already due to run
	}
}

func (link *connection) work() {
	defer close(link.done)
	for {
		select {
		case <-link.quit:
			return
		case <-link.wake:
			link.mutex.Lock()
			zoomTo, waiting := link.zoom, link.features
			link.zoom, link.features = nil, map[hotkey.Action]*request{}
			link.mutex.Unlock()
			if zoomTo != nil {
				link.applyZoom(*zoomTo)
			}
			for _, action := range hotkey.Actions { // a fixed order
				if next := waiting[action]; next != nil {
					link.applyFeature(*next)
				}
			}
		}
	}
}

func (link *connection) applyZoom(wanted request) {
	start := time.Now()
	if err := link.device.SetMagnification(wanted.magnification); err != nil {
		link.core.deviceFailed(link, fmt.Errorf("%s %.2fx failed: %w", wanted.action, wanted.magnification, err))
		return
	}
	link.core.deviceWorked(link)
	if !wanted.quiet {
		link.core.log.Printf("%s %.2fx: queued %v, command %v", wanted.action, wanted.magnification, start.Sub(wanted.pressedAt), time.Since(start))
	}
}

// applyFeature toggles a camera feature (tracking from the camera's actual
// current mode; gestures from their current bits). A failure is logged but
// doesn't drop the camera: zoom may still work.
func (link *connection) applyFeature(wanted request) {
	var toggle func() (bool, error)
	switch wanted.action {
	case hotkey.Tracking:
		if tracker, ok := link.device.(camera.Tracker); ok {
			toggle = tracker.ToggleTracking
		}
	case hotkey.Gestures:
		if controller, ok := link.device.(camera.GestureController); ok {
			toggle = controller.ToggleGestures
		}
	}
	if toggle == nil {
		link.core.log.Printf("%s: not supported by %s", wanted.action, link.info.Name)
		return
	}
	start := time.Now()
	on, err := toggle()
	if err != nil {
		link.core.log.Printf("%s on %s: %v", wanted.action, link.info.Name, err)
		return
	}
	state := "off"
	if on {
		state = "on"
	}
	link.core.log.Printf("%s: now %s; queued %v, command %v", wanted.action, state, start.Sub(wanted.pressedAt), time.Since(start))
}

func (link *connection) close() {
	link.once.Do(func() {
		close(link.quit)
		<-link.done
		link.device.Close()
	})
}
