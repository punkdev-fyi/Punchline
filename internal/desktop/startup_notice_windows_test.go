//go:build windows

package desktop

import "testing"

func TestNotificationTextLimitMatchesWindows(t *testing.T) {
	// One place is taken by the terminating zero.
	if limit := len(notifyIconData{}.Info) - 1; limit != notificationTextLimit {
		t.Fatalf("Windows shows %d characters, not %d", limit, notificationTextLimit)
	}
}
