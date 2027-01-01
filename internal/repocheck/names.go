package repocheck

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// emptyNames say nothing about what they hold (engineering datum 0.5).
var emptyNames = map[string]bool{
	"mgr": true, "svc": true, "util": true, "helper": true, "data": true, "item": true,
	"tmp": true, "buf": true, "msg": true, "cb": true, "handle": true, "process": true,
	"run": true, "execute": true, "ctx": true,
}

// CheckNames looks in every Go file under root for declared names that are a
// single letter or one of emptyNames.
func CheckNames(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != root && unscannedDirectories[entry.Name()] {
			return filepath.SkipDir
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		violations, err := nameViolations(filepath.ToSlash(mustRel(root, path)), content)
		found = append(found, violations...)
		return err
	})
	return found, err
}

func nameViolations(path string, content []byte) ([]string, error) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, path, content, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var violations []string
	check := func(names ...*ast.Ident) {
		for _, name := range names {
			if name == nil || name.Name == "_" {
				continue
			}
			if len(name.Name) == 1 || emptyNames[strings.ToLower(name.Name)] {
				violations = append(violations, fmt.Sprintf("%s:%d: %q does not say what it is",
					path, files.Position(name.Pos()).Line, name.Name))
			}
		}
	}
	// The counter of a loop may be a single letter, so its declaration is skipped.
	counters := map[ast.Node]bool{}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch declared := node.(type) {
		case *ast.ImportSpec:
			check(declared.Name)
		case *ast.FuncDecl:
			check(declared.Name)
		case *ast.TypeSpec:
			check(declared.Name)
		case *ast.ValueSpec:
			check(declared.Names...)
		case *ast.Field:
			if !isTestingHandle(declared.Type) {
				check(declared.Names...)
			}
		case *ast.ForStmt:
			if declared.Init != nil {
				counters[declared.Init] = true
			}
		case *ast.RangeStmt:
			if value, ok := declared.Value.(*ast.Ident); ok && declared.Tok == token.DEFINE {
				check(value)
			}
		case *ast.AssignStmt:
			if declared.Tok == token.DEFINE && !counters[declared] {
				for _, assigned := range declared.Lhs {
					if name, ok := assigned.(*ast.Ident); ok {
						check(name)
					}
				}
			}
		}
		return true
	})
	return violations, nil
}

// isTestingHandle reports a parameter of the testing package's own types, which
// Go names t, f and b everywhere.
func isTestingHandle(declaredType ast.Expr) bool {
	pointer, ok := declaredType.(*ast.StarExpr)
	if !ok {
		return false
	}
	selector, ok := pointer.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	packageName, ok := selector.X.(*ast.Ident)
	return ok && packageName.Name == "testing"
}
