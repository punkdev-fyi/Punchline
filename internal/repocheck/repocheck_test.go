package repocheck

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryBoundaries(t *testing.T) {
	violations, err := Check(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func TestDetectsViolations(t *testing.T) {
	root := t.TempDir()
	write := func(relative, source string) {
		path := filepath.Join(root, relative)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(source), 0o644)
	}
	write("internal/app/a.go", `package app
import (_ "github.com/thescottbot/punchline/internal/desktop"; _ "unsafe"; _ "net/http")`)
	write("internal/desktop/d.go", `package desktop
import _ "github.com/thescottbot/punchline/internal/camera/streamcam"`)
	violations, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 4 {
		t.Fatalf("got %d: %q", len(violations), violations)
	}
}
