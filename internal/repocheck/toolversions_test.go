package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryToolVersions(t *testing.T) {
	if err := CheckToolVersions(filepath.Join("..", "..")); err != nil {
		t.Error(err)
	}
}

func TestToolVersionRules(t *testing.T) {
	const goModule = "module example\n\ngo 1.27.3\n"
	for name, example := range map[string]struct{ module, mise, problem string }{
		"the same":         {goModule, "[tools]\ngo = \"1.27.3\"\n", ""},
		"another version":  {goModule, "[tools]\ngo = \"1.27.5\"\n", "must name the same Go"},
		"a loose version":  {goModule, "[tools]\ngo = \"1.27\"\n", "must name the same Go"},
		"none in mise":     {goModule, "[tools]\n", "mise.toml names no Go version"},
		"none in go.mod":   {"module example\n", "[tools]\ngo = \"1.27.3\"\n", "go.mod names no Go version"},
		"no mise.toml yet": {goModule, "", "mise.toml"},
	} {
		root := t.TempDir()
		for file, content := range map[string]string{"go.mod": example.module, "mise.toml": example.mise} {
			if content == "" {
				continue
			}
			if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		err := CheckToolVersions(root)
		if example.problem == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), example.problem) {
			t.Errorf("%s: want %q, got %v", name, example.problem, err)
		}
	}
}
