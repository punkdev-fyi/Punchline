package repocheck

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// The dashes engineering datum 0.8 forbids, as code points so that this file
// does not hold what it looks for.
const forbiddenDashes = string(rune(0x2013)) + string(rune(0x2014))

// unscannedDirectories hold nothing that is tracked: Git's own state, and the
// build output named in .gitignore.
var unscannedDirectories = map[string]bool{".git": true, "dist": true}

type proseViolation struct {
	path   string
	line   int
	reason string
}

func (violation proseViolation) String() string {
	return fmt.Sprintf("%s:%d: %s", violation.path, violation.line, violation.reason)
}

// CheckProse looks in every text file under root for the dashes the datum
// forbids, and for the runs of hyphens a document converter leaves in their place.
func CheckProse(root string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(fullPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if fullPath != root && unscannedDirectories[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(fullPath)
		if err != nil {
			return err
		}
		if bytes.IndexByte(content, 0) >= 0 { // binary
			return nil
		}
		relativePath, err := filepath.Rel(root, fullPath)
		if err != nil {
			return err
		}
		for _, violation := range proseViolations(filepath.ToSlash(relativePath), content) {
			found = append(found, violation.String())
		}
		return nil
	})
	return found, err
}

// proseViolations reports dashes anywhere in the file, and hyphen runs only in
// its prose: a decrement or the end of a command's options is code.
func proseViolations(filePath string, content []byte) []proseViolation {
	var violations []proseViolation
	lines := strings.Split(string(content), "\n")
	for index, line := range lines {
		if strings.ContainsAny(line, forbiddenDashes) {
			violations = append(violations, proseViolation{filePath, index + 1,
				"en or em dash: use a comma, colon, semicolon, parentheses or a new sentence"})
		}
	}
	checkProse := func(text string, firstLine int) {
		for index, line := range strings.Split(text, "\n") {
			if hasHyphenRun(line) {
				violations = append(violations, proseViolation{filePath, firstLine + index, "run of hyphens in prose"})
			}
		}
	}
	switch path.Ext(filePath) {
	case ".go":
		forGoProse(content, checkProse)
	case ".md", ".txt", "":
		// Hook scripts have no extension, so they are told apart by their first line.
		if !strings.HasPrefix(lines[0], "#!") {
			checkProse(string(content), 1)
			break
		}
		fallthrough
	case ".sh", ".ps1", ".yml":
		forLineComments(lines, "#", checkProse)
	case ".c", ".h", ".m":
		forLineComments(lines, "//", checkProse)
	}
	return violations
}

// forGoProse passes on each comment and string of a Go file with its first line.
func forGoProse(content []byte, check func(text string, firstLine int)) {
	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(content))
	var source scanner.Scanner
	// Syntax errors are the compiler's to report.
	source.Init(file, content, func(token.Position, string) {}, scanner.ScanComments)
	for {
		position, kind, literal := source.Scan()
		switch kind {
		case token.EOF:
			return
		case token.COMMENT:
			check(literal, file.Line(position))
		case token.STRING:
			// What the string holds is the prose, not how it is written.
			if value, err := strconv.Unquote(literal); err == nil {
				if strings.HasPrefix(literal, "\"") {
					value = strings.ReplaceAll(value, "\n", " ")
				}
				check(value, file.Line(position))
			}
		}
	}
}

func forLineComments(lines []string, marker string, check func(text string, firstLine int)) {
	for index, line := range lines {
		if start := strings.Index(line, marker); start >= 0 && (start == 0 || strings.ContainsRune(" \t", rune(line[start-1]))) {
			check(line[start:], index+1)
		}
	}
}

// hasHyphenRun reports a run of two or more hyphens that is not a command line
// option, a Markdown table separator or the mark of an HTML comment.
func hasHyphenRun(line string) bool {
	if strings.Contains(line, "|") && strings.Trim(line, "|-: \t") == "" {
		return false
	}
	line = strings.NewReplacer("<!--", "", "-->", "").Replace(line)
	for start := 0; start < len(line); start++ {
		if line[start] != '-' {
			continue
		}
		end := start
		for end < len(line) && line[end] == '-' {
			end++
		}
		if length := end - start; length > 1 && !(length == 2 && isOption(line, start)) {
			return true
		}
		start = end
	}
	return false
}

// isOption reports whether the two hyphens at start open an option such as the
// race option of a build: at the start of a word and followed by a letter.
func isOption(line string, start int) bool {
	startsWord := start == 0 || strings.ContainsRune(" \t`'\"([=", rune(line[start-1]))
	if !startsWord || start+2 >= len(line) {
		return false
	}
	following := line[start+2] | 0x20 // lower case
	return following >= 'a' && following <= 'z'
}
