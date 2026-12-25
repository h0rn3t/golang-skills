package main

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var complexWork = regexp.MustCompile(`(?i)\b(http\w*|grpc|sql|database|storage|persistence|repository|concurren\w*|goroutines?|sync|synctest|integration|network|filesystem|subprocess|authentication|authorization|security|migration\w*|rollback|cache|mutex|channels?|unsafe|os\.|time\.)\b`)

// Only choose compact delivery for an identifiable package with a documented stub.
func localBodies(prompt string, files []string) bool {
	if len(files) == 0 || complexWork.MatchString(prompt) || sharesState(prompt) {
		return false
	}
	dir := filepath.Dir(files[0])
	if !filepath.IsAbs(dir) {
		return false
	}
	for _, path := range files {
		if filepath.Dir(path) != dir {
			return false
		}
	}
	stub := false
	for _, path := range goFiles(dir) {
		data, err := os.ReadFile(path)
		if err != nil || len(promptHints(path, string(data))) > 0 || complexWork.Match(data) {
			return false
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ParseComments)
		if err != nil {
			return false
		}
		for _, imp := range file.Imports {
			switch imp.Path.Value {
			case `"fmt"`, `"sort"`, `"slices"`, `"maps"`, `"strings"`, `"math"`, `"strconv"`, `"unicode"`, `"unicode/utf8"`, `"bytes"`:
			default:
				return false
			}
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Doc == nil || fn.Body == nil {
				continue
			}
			if len(fn.Body.List) == 0 {
				stub = true
				continue
			}
			if len(fn.Body.List) != 1 {
				continue
			}
			stmt, ok := fn.Body.List[0].(*ast.ExprStmt)
			if !ok {
				continue
			}
			call, ok := stmt.X.(*ast.CallExpr)
			if ok && isPanic(call.Fun) {
				stub = true
			}
		}
	}
	return stub
}

func compactVersion(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "skills/go-code/SKILL.md"))
	if err != nil {
		return ""
	}
	_, rest, ok := strings.Cut(string(data), "<!-- compact-go-v1 -->")
	block, _, end := strings.Cut(rest, "<!-- /compact-go -->")
	if !ok || !end || strings.TrimSpace(block) == "" {
		return ""
	}
	// A partial installation or stale generated copy cannot supply the gate.
	var excerpts []string
	for _, owner := range []string{"style-core", "testing", "linting"} {
		src, err := os.ReadFile(filepath.Join(root, "skills", "go-"+owner, "SKILL.md"))
		if err != nil {
			return ""
		}
		_, rest, ok := strings.Cut(string(src), "<!-- compact-owner -->")
		excerpt, _, end := strings.Cut(rest, "<!-- /compact-go -->")
		if !ok || !end || strings.TrimSpace(excerpt) == "" {
			return ""
		}
		excerpts = append(excerpts, strings.TrimSpace(excerpt))
	}
	if strings.TrimSpace(block) != strings.Join(excerpts, "\n\n") {
		return ""
	}
	version, _ := os.ReadFile(filepath.Join(root, ".claude-plugin/plugin.json"))
	return fmt.Sprintf("%x", sha256.Sum256(append(data, version...)))
}

func compactCurrent(root, state string) bool {
	if !isFile(filepath.Join(state, "local-package")) || isFile(filepath.Join(state, "expanded")) {
		return false
	}
	stamp, err := os.ReadFile(filepath.Join(state, "embedded"))
	return err == nil && len(stamp) > 0 && string(stamp) == compactVersion(root)
}

// Return extra owners on escalation. Keep escalation sticky through retries.
func compactEdit(root, state, path string, d event) string {
	dir, _ := os.ReadFile(filepath.Join(state, "local-package"))
	ti := d.toolInput()
	text := ti.str("content") + "\n" + ti.str("new_string")
	if edits, ok := ti["edits"].([]any); ok {
		for _, edit := range edits {
			m, _ := edit.(map[string]any)
			text += "\n" + event(m).str("new_string")
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(d.str("cwd"), path)
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return "go-style-core go-testing"
	}
	if data, err := os.ReadFile(path); err == nil {
		text += "\n" + string(data)
	} else if !os.IsNotExist(err) {
		return "go-style-core go-testing"
	}
	owners := promptHints("body.go", text)
	if httpServing.MatchString(text) {
		owners = append(owners, "go-http", "go-security")
	}
	if d.str("tool_name") == "Read" {
		if len(owners) > 0 || complexWork.MatchString(text) {
			_ = touch(filepath.Join(state, "expanded"))
			for _, owner := range owners {
				_ = touch(filepath.Join(state, "required-"+owner))
			}
		}
		return ""
	}
	if entries, err := os.ReadDir(state); err == nil {
		for _, entry := range entries {
			if name, ok := strings.CutPrefix(entry.Name(), "required-go-"); ok && sessionName.MatchString(name) {
				owners = append(owners, "go-"+name)
			}
		}
	}
	if len(owners) == 0 && !complexWork.MatchString(text) && string(dir) == filepath.Dir(path) && compactCurrent(root, state) {
		return "embedded"
	}
	if len(owners) > 0 || complexWork.MatchString(text) || string(dir) != filepath.Dir(path) {
		_ = touch(filepath.Join(state, "expanded"))
	}
	return strings.Join(dedupe(append(owners, "go-style-core", "go-testing")), " ")
}

func isPanic(expr ast.Expr) bool { id, ok := expr.(*ast.Ident); return ok && id.Name == "panic" }
