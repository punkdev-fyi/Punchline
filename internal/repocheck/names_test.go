package repocheck

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryNames(t *testing.T) {
	violations, err := CheckNames(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func TestNameRules(t *testing.T) {
	for source, name := range map[string]string{
		"func read(b []byte) {}":                                      "b",
		"func read() (n int) { return 0 }":                            "n",
		"func (s server) read() {}":                                   "s",
		"type server struct{ c int }":                                 "c",
		"var x int":                                                   "x",
		"func read() { a, total := 1, 2; _, _ = a, total }":           "a",
		"func read() { for _, v := range []int{} { _ = v } }":         "v",
		"func read() { call := func(e error) {}; _ = call }":          "e",
		"func run() {}":                                               "run",
		"type server struct{ Data int }":                              "Data",
		"func read(tmp string) {}":                                    "tmp",
		"func read() { for i := 0; i < 3; i++ { _ = i } }":            "",
		"func read() { for x := range 3 { _ = x } }":                  "",
		"func read(t *testing.T, f *testing.F) {}":                    "",
		"func read(_ int) { value := 1; _ = value }":                  "",
		"func process2(dataset, message string) {}":                   "",
		"func read() { if value, ok := 1, true; ok { _ = value } }":   "",
		"import c \"strings\"\n\nfunc read() { _ = c.ToUpper(\"\") }": "c",
	} {
		violations, err := nameViolations("a.go", []byte("package a\n\n"+source+"\n"))
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if name == "" {
			if len(violations) != 0 {
				t.Errorf("%s: should pass, got %v", source, violations)
			}
			continue
		}
		if len(violations) != 1 || !strings.Contains(violations[0], `"`+name+`"`) {
			t.Errorf("%s: want one violation naming %q, got %v", source, name, violations)
		}
	}
}
