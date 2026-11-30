package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// complexityMain implements `complexity <limit> <file> <basedir>`: the
// functions in file whose cyclomatic complexity is past limit and higher than
// anywhere in the package's baseline, the non-test .go files in basedir. The
// whole package is the baseline so that a function moved to another file is
// not new; an empty basedir makes every function new. Unparsable source
// prints nothing: the edit hook's other checks already report it.
func complexityMain(args []string) int {
	if len(args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: helper complexity <limit> <file> <basedir>")
		return 2
	}
	limit, err := strconv.Atoi(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: complexity: limit:", err)
		return 2
	}
	src, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: complexity:", err)
		return 2
	}
	after, err := cyclomatic(src)
	if err != nil {
		return 0
	}
	entries, err := os.ReadDir(args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: complexity: baseline:", err)
		return 2
	}
	before := make(map[string]int)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		base, err := os.ReadFile(filepath.Join(args[2], e.Name()))
		if err != nil {
			fmt.Fprintln(os.Stderr, "helper: complexity: baseline:", err)
			return 2
		}
		funcs, err := cyclomatic(base)
		if err != nil {
			return 0
		}
		for name, n := range funcs {
			before[name] = max(before[name], n)
		}
	}
	grown := complexityGrowth(before, after, limit)
	if len(grown) == 0 {
		return 0
	}
	const shown = 5
	fmt.Printf("complexity %s, since HEAD (limit %d):\n", args[1], limit)
	for _, line := range grown[:min(shown, len(grown))] {
		fmt.Println("  " + line)
	}
	if len(grown) > shown {
		fmt.Printf("  ... %d more\n", len(grown)-shown)
	}
	fmt.Println("Each later change lands in these branches; before the next one, split out a step or turn parallel branches into a table. GOLANG_SKILLS_EDIT_COMPLEXITY=off silences this note.")
	return 0
}

// cyclomatic returns the cyclomatic complexity of each function in src,
// counted as gocyclo counts it — one, plus each if, for, range, non-default
// case or comm clause, && and ||, with function literals counted toward the
// function that holds them — except an error check that only returns
// (errReturn). Methods are keyed by receiver type, "*T.M".
func cyclomatic(src []byte) (map[string]int, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	funcs := make(map[string]int)
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		n := 1
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.IfStmt:
				if !errReturn(node) {
					n++
				}
			case *ast.ForStmt, *ast.RangeStmt:
				n++
			case *ast.CaseClause:
				if node.List != nil {
					n++
				}
			case *ast.CommClause:
				if node.Comm != nil {
					n++
				}
			case *ast.BinaryExpr:
				if node.Op == token.LAND || node.Op == token.LOR {
					n++
				}
			}
			return true
		})
		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			name = types.ExprString(fn.Recv.List[0].Type) + "." + name
		}
		// Several init functions share a name; the most complex one stands for them.
		funcs[name] = max(funcs[name], n)
	}
	return funcs, nil
}

// errReturn reports whether s is `if err != nil { return ... }` with no else.
// gocyclo counts it as a branch, yet a chain of them leaves a function as
// flat as it reads; replayed over five Go repositories, dropping these checks
// cut the noted file edits by 10 to 43 percent.
func errReturn(s *ast.IfStmt) bool {
	cond, ok := s.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ || s.Else != nil || len(s.Body.List) != 1 {
		return false
	}
	if _, ok := s.Body.List[0].(*ast.ReturnStmt); !ok {
		return false
	}
	x, xok := cond.X.(*ast.Ident)
	y, yok := cond.Y.(*ast.Ident)
	return xok && yok && y.Name == "nil" && strings.HasSuffix(strings.ToLower(x.Name), "err")
}

// complexityGrowth lists the functions in after that are past limit and more
// complex than in before, the most complex first. A function absent from
// before is new. One already past the limit that did not grow is older debt
// and is not listed.
func complexityGrowth(before, after map[string]int, limit int) []string {
	var names []string
	for name, now := range after {
		if now > limit && now > before[name] {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(after[b], after[a]), strings.Compare(a, b))
	})
	lines := make([]string, 0, len(names))
	for _, name := range names {
		if was := before[name]; was > 0 {
			lines = append(lines, fmt.Sprintf("%s: cyclomatic %d -> %d", name, was, after[name]))
		} else {
			lines = append(lines, fmt.Sprintf("%s: new, cyclomatic %d", name, after[name]))
		}
	}
	return lines
}
