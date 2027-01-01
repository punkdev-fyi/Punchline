// Package repocheck enforces the architecture's import boundaries:
//
//   - Only the OS-facing packages may use syscall, unsafe, x/sys or CGo.
//   - The application core and its model packages never import desktop
//     integration or camera adapters/backends.
//   - Desktop integration never imports camera adapters or backends.
//   - Nothing imports networking packages (no telemetry, no network).
//
// It also keeps the dashes the engineering datum forbids out of every text file,
// and names that say nothing out of the code.
package repocheck

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const module = "github.com/thescottbot/punchline"

// osPackages may touch the operating system directly.
var osPackages = map[string]bool{
	"internal/desktop": true,
	"internal/uvc":     true,
	"internal/midi":    true,
}

var osImports = []string{"syscall", "unsafe", "C", "golang.org/x/sys"}

var networkImports = []string{"net", "crypto/tls"}

// pure packages: application logic and models.
var pure = []string{
	"internal/app", "internal/camera", "internal/camera/mock", "internal/zoom", "internal/hotkey",
	"internal/settings", "internal/icon", "internal/eventlog", "internal/product",
}

var forbiddenForPure = []string{"internal/desktop", "internal/uvc", "internal/camera/"}

var forbiddenForDesktop = []string{"internal/uvc", "internal/camera/"}

// matchesAny: entries ending in "/" match strict subpackages only (so
// "internal/camera/" forbids adapters but not the camera interface);
// other entries match the package and its subpackages.
func matchesAny(local string, list []string) bool {
	for _, listed := range list {
		if strings.HasSuffix(listed, "/") {
			if strings.HasPrefix(local, listed) {
				return true
			}
		} else if hasPrefixPath(local, listed) {
			return true
		}
	}
	return false
}

func hasPrefixPath(importPath, path string) bool {
	return importPath == path || strings.HasPrefix(importPath, path+"/")
}

// Check scans root and returns one message per violation.
func Check(root string) ([]string, error) {
	var violations []string
	files := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor" || name == "third_party") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		relative, _ := filepath.Rel(root, filepath.Dir(path))
		packagePath := filepath.ToSlash(relative)
		parsed, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		file := filepath.ToSlash(mustRel(root, path))
		test := strings.HasSuffix(path, "_test.go")
		for _, spec := range parsed.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			local := strings.TrimPrefix(importPath, module+"/")
			isLocal := local != importPath
			for _, name := range networkImports {
				if hasPrefixPath(importPath, name) {
					violations = append(violations, fmt.Sprintf("%s: network import %q", file, importPath))
				}
			}
			if !osPackages[packagePath] && !test {
				for _, restricted := range osImports {
					if hasPrefixPath(importPath, restricted) {
						violations = append(violations, fmt.Sprintf("%s: OS import %q outside OS-facing packages", file, importPath))
					}
				}
			}
			if !isLocal {
				continue
			}
			mockInTest := test && local == "internal/camera/mock"
			for _, purePackage := range pure {
				if packagePath == purePackage && matchesAny(local, forbiddenForPure) && !mockInTest {
					violations = append(violations, fmt.Sprintf("%s: core package imports %q", file, importPath))
				}
			}
			if packagePath == "internal/desktop" && matchesAny(local, forbiddenForDesktop) && !mockInTest {
				violations = append(violations, fmt.Sprintf("%s: desktop imports camera implementation %q", file, importPath))
			}
		}
		return nil
	})
	sort.Strings(violations)
	return violations, err
}

func mustRel(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return relative
}
