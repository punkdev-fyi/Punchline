package desktop

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestStartupNoticeForOneProblemOrNone(t *testing.T) {
	if title, text := startupNotice(nil, nil); title != "" || text != "" {
		t.Errorf("nothing wrong: %q %q", title, text)
	}
	if title, text := startupNotice(errors.New("F14 is in use"), nil); title != "Hotkey problem" || text != "F14 is in use" {
		t.Errorf("hotkey only: %q %q", title, text)
	}
	if title, text := startupNotice(nil, []string{"first", "second"}); title != "Settings" || text != "first\nsecond" {
		t.Errorf("settings only: %q %q", title, text)
	}
}

// Windows shows one notification of limited length, so both problems share it
// and neither may push the other out (DCU-029).
func TestStartupNoticeMentionsBothProblems(t *testing.T) {
	for name, problems := range map[string]struct{ hotkey, settings string }{
		"short": {"F14 is in use", "normalZoom: out of range"},
		"long":  {"F14 is in use " + strings.Repeat("h", 400), "normalZoom: out of range " + strings.Repeat("s", 400)},
	} {
		title, text := startupNotice(errors.New(problems.hotkey), []string{problems.settings})
		if title != "Hotkey and settings problems" {
			t.Errorf("%s: title %q", name, title)
		}
		if !strings.Contains(text, "F14 is in use") || !strings.Contains(text, "normalZoom: out of range") {
			t.Errorf("%s: a problem is missing from %q", name, text)
		}
		if length := len(utf16.Encode([]rune(text))); length > notificationTextLimit {
			t.Errorf("%s: %d characters; Windows shows %d", name, length, notificationTextLimit)
		}
	}
}
