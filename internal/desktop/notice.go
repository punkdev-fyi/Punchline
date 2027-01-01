package desktop

// notice is a message for the user.
type notice struct {
	title, text string
	warning     bool
}

// noticeHolder keeps the latest notice given before the tray icon exists. At
// login the taskbar can be later than the application.
type noticeHolder struct{ waiting *notice }

// showNow reports whether pending can be shown, and keeps it when it cannot.
func (holder *noticeHolder) showNow(pending notice, trayReady bool) bool {
	if !trayReady {
		holder.waiting = &pending
	}
	return trayReady
}

// release hands over the notice that was waiting, once.
func (holder *noticeHolder) release() (notice, bool) {
	if holder.waiting == nil {
		return notice{}, false
	}
	pending := *holder.waiting
	holder.waiting = nil
	return pending, true
}
