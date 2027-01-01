//go:build darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsTemporary(t *testing.T) {
	if !isTemporary(filepath.Join(os.TempDir(), "go-build123", "b001", "exe", "punchline")) {
		t.Error("go run build not temporary")
	}
	if isTemporary("/Users/x/Applications/Punchline.app/Contents/MacOS/punchline") {
		t.Error("installed app reported temporary")
	}
}

func TestLaunchAgentPlistEscapes(t *testing.T) {
	path := string(launchAgentPlist("/Users/a&b/App <1>.app/Contents/MacOS/punchline"))
	if !strings.Contains(path, "<string>/Users/a&amp;b/App &lt;1&gt;.app/Contents/MacOS/punchline</string>") {
		t.Fatal(path)
	}
	if !strings.Contains(path, "<string>com.thescottbot.punchline</string>") {
		t.Fatal("label missing")
	}
}

// The install script writes the same LaunchAgent as the menu toggle.
func TestScriptPlistMatchesApp(t *testing.T) {
	content, err := os.ReadFile("../../scripts/macos/punchline.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(content)
	const open = "cat > \"$PLIST.tmp\" <<EOF\n"
	start := strings.Index(script, open)
	if start < 0 {
		t.Fatal("plist heredoc not found in script")
	}
	body := script[start+len(open):]
	body = body[:strings.Index(body, "\nEOF\n")+1]
	executable := "/Users/a&b/Applications/Punchline.app/Contents/MacOS/punchline"
	body = strings.NewReplacer(
		"$LABEL", "com.thescottbot.punchline",
		`$(xml_escape "$EXE")`, "/Users/a&amp;b/Applications/Punchline.app/Contents/MacOS/punchline",
	).Replace(body)
	if want := string(launchAgentPlist(executable)); body != want {
		t.Fatalf("script plist differs from app plist:\nscript:\n%s\napp:\n%s", body, want)
	}
}
