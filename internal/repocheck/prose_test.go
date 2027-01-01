package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Built from code points and joined strings, because a literal dash or hyphen run
// in this file would break the check these tests prove.
const (
	enDash       = string(rune(0x2013))
	emDash       = string(rune(0x2014))
	doubleHyphen = "-" + "-"
	tripleHyphen = "-" + "-" + "-"
)

func TestRepositoryProse(t *testing.T) {
	violations, err := CheckProse(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func TestProseRules(t *testing.T) {
	for _, example := range []struct {
		name, path, content string
		line                int // of the one violation expected, 0 for none
	}{
		{"en dash", "notes.md", "one\ntwo " + enDash + " three\n", 2},
		{"em dash", "notes.md", "one" + emDash + "two\n", 1},
		{"em dash in Go", "a.go", "package a\n\nconst label = \"a" + emDash + "b\"\n", 3},
		{"spaced double hyphen", "notes.md", "one " + doubleHyphen + " two\n", 1},
		{"joined double hyphen", "notes.md", "one" + doubleHyphen + "two\n", 1},
		{"rule of hyphens", "notes.md", "one\n" + tripleHyphen + "\n", 2},
		{"hyphens in a Go comment", "a.go", "package a\n\n// one " + doubleHyphen + " two\n", 3},
		{"hyphens in a Go string", "a.go", "package a\n\nconst label = \"one " + doubleHyphen + " two\"\n", 3},
		{"hyphens in a C comment", "a.m", "// " + tripleHyphen + "- part\n", 1},
		{"table separator", "notes.md", "| a | b |\n|" + tripleHyphen + "|:" + tripleHyphen + ":|\n", 0},
		{"long option", "notes.md", "Run `tool " + doubleHyphen + "option` with [" + doubleHyphen + "other]\n", 0},
		{"Go decrement", "a.go", "package a\n\nfunc b(c int) { c" + doubleHyphen + " }\n", 0},
		{"options end in a script", "a.sh", "git add " + doubleHyphen + " file\n", 0},
		{"plain prose", "notes.md", "A well-behaved sentence - nearly.\n", 0},
	} {
		violations := proseViolations(example.path, []byte(example.content))
		if example.line == 0 {
			if len(violations) != 0 {
				t.Errorf("%s: should pass, got %v", example.name, violations)
			}
			continue
		}
		if len(violations) != 1 || violations[0].line != example.line {
			t.Errorf("%s: want one violation on line %d, got %v", example.name, example.line, violations)
		}
	}
}

func TestCheckProseWalksTheTree(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"docs/notes.md":     "a" + emDash + "b",
		".github/ci.yml":    "# a" + enDash + "b",
		".git/description":  "a" + emDash + "b",
		"dist/notes.txt":    "a" + emDash + "b",
		"internal/icon.png": "\x00" + emDash,
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	violations, err := CheckProse(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 2 || !strings.HasPrefix(violations[0], ".github/ci.yml:1: ") || !strings.HasPrefix(violations[1], "docs/notes.md:1: ") {
		t.Fatalf("got %q", violations)
	}
}
