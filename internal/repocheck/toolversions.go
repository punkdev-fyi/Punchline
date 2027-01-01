package repocheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var (
	moduleGoVersion = regexp.MustCompile(`(?m)^go (\S+)$`)
	miseGoVersion   = regexp.MustCompile(`(?m)^go = "([^"]+)"$`)
)

// CheckToolVersions compares the Go that mise.toml fetches with the one go.mod
// names, which continuous integration uses.
func CheckToolVersions(root string) error {
	var versions []string
	for _, source := range []struct {
		file    string
		pattern *regexp.Regexp
	}{{"go.mod", moduleGoVersion}, {"mise.toml", miseGoVersion}} {
		content, err := os.ReadFile(filepath.Join(root, source.file))
		if err != nil {
			return err
		}
		found := source.pattern.FindSubmatch(content)
		if found == nil {
			return fmt.Errorf("%s names no Go version", source.file)
		}
		versions = append(versions, string(found[1]))
	}
	if versions[0] != versions[1] {
		return fmt.Errorf("go.mod and mise.toml must name the same Go: %s and %s", versions[0], versions[1])
	}
	return nil
}
