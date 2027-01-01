package desktop

// notice is a message for the user.
type notice struct {
	title, text string
	warning     bool
}

// noticeHolder keeps the latest notice given before the tray icon exists. At
// login the taskbar can be later than the application.
type noticeHolder struct{ waiting *notice }

// showNow reports whether n can be shown, and keeps it when it cannot.
func (h *noticeHolder) showNow(n notice, trayReady bool) bool {
	if !trayReady {
		h.waiting = &n
	}
	return trayReady
}

// release hands over the notice that was waiting, once.
func (h *noticeHolder) release() (notice, bool) {
	if h.waiting == nil {
		return notice{}, false
	}
	n := *h.waiting
	h.waiting = nil
	return n, true
}
