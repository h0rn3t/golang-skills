// Command check-bounds-ast is the helper check-bounds.sh builds and runs: it
// reports syntax that sizes work by a request with no bound in sight. It
// reads syntax only; --help lives in the wrapper.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type parseError struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

type options struct {
	jsonOutput bool
	limit      int
	target     string
}

const directive = "check-bounds:ok"

var compressPaths = []string{"compress/gzip", "compress/zlib", "compress/flate", "compress/lzw", "compress/bzip2"}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	files, err := findGoFiles(opts.target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}
	if len(files) == 0 {
		if opts.jsonOutput {
			fmt.Println(`{"findings":[],"total":0,"truncated":false,"status":"no_go_files"}`)
		} else {
			fmt.Printf("No Go files found in: %s\n", opts.target)
		}
		return
	}

	findings := []finding{}
	var parseErrors []parseError
	for _, file := range files {
		fileFindings, err := analyzeFile(file)
		if err != nil {
			parseErrors = append(parseErrors, parseError{File: file, Message: err.Error()})
			continue
		}
		findings = append(findings, fileFindings...)
	}
	slices.SortFunc(findings, func(a, b finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})

	total := len(findings)
	truncated := opts.limit > 0 && total > opts.limit
	if truncated {
		findings = findings[:opts.limit]
	}
	if opts.jsonOutput {
		out := struct {
			Findings    []finding    `json:"findings"`
			Total       int          `json:"total"`
			Truncated   bool         `json:"truncated"`
			Status      string       `json:"status,omitempty"`
			ParseErrors []parseError `json:"parse_errors,omitempty"`
		}{Findings: findings, Total: total, Truncated: truncated, ParseErrors: parseErrors}
		if len(parseErrors) > 0 {
			out.Status = "parse_error"
		}
		data, err := json.Marshal(out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: marshal JSON: %v\n", err)
			os.Exit(2)
		}
		fmt.Println(string(data))
	} else {
		printText(findings, parseErrors, total, truncated)
	}

	if len(parseErrors) > 0 {
		os.Exit(2)
	}
	if total > 0 {
		os.Exit(1)
	}
}

func printText(shown []finding, parseErrors []parseError, total int, truncated bool) {
	if len(parseErrors) > 0 {
		fmt.Println("Malformed Go files:")
		fmt.Println()
		for _, pe := range parseErrors {
			fmt.Printf("  %s  %s\n", pe.File, pe.Message)
		}
		fmt.Println()
	}
	switch {
	case total == 0 && len(parseErrors) == 0:
		fmt.Println("No unbounded work found.")
	case total > 0:
		fmt.Println("Unbounded work found:")
		fmt.Println()
		for _, f := range shown {
			fmt.Printf("  %s:%d  [%s] %s\n", f.File, f.Line, f.Rule, f.Message)
		}
		if truncated {
			fmt.Printf("  ... and %d more (use --limit to adjust)\n", total-len(shown))
		}
		fmt.Println()
		fmt.Printf("Total: %d finding(s)\n", total)
	}
}

// analyzeFile reports the findings in one file; a generated file has none,
// since its author is the generator.
func analyzeFile(path string) ([]finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}

	c := &checker{fset: fset, path: path, imports: importNames(file)}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			c.checkFunc(fn)
		}
	}

	suppressed := map[int]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			text := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
			rest, ok := strings.CutPrefix(text, directive)
			if !ok || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
				continue
			}
			line := fset.Position(comment.Pos()).Line
			if strings.TrimSpace(rest) == "" {
				c.report(comment.Pos(), "suppression-without-reason",
					directive+" needs a reason after it; without one it suppresses nothing")
				continue
			}
			suppressed[line], suppressed[line+1] = true, true
		}
	}
	return slices.DeleteFunc(c.findings, func(f finding) bool {
		return f.Rule != "suppression-without-reason" && suppressed[f.Line]
	}), nil
}

// importNames maps each name a file uses for an import to its path.
func importNames(file *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := ""
		if spec.Name != nil {
			name = spec.Name.Name
		} else {
			elems := strings.Split(path, "/")
			name = elems[len(elems)-1]
			if isMajorVersion(name) && len(elems) > 1 {
				name = elems[len(elems)-2]
			}
		}
		if name != "_" && name != "." {
			names[name] = path
		}
	}
	return names
}

func isMajorVersion(elem string) bool {
	n, ok := strings.CutPrefix(elem, "v")
	_, err := strconv.Atoi(n)
	return ok && err == nil
}

type checker struct {
	fset     *token.FileSet
	path     string
	imports  map[string]string
	findings []finding
}

func (c *checker) report(pos token.Pos, rule, message string) {
	c.findings = append(c.findings, finding{File: c.path, Line: c.fset.Position(pos).Line, Rule: rule, Message: message})
}

// pkgCall reports whether expr is a call of path.<one of funcs>, through
// whatever name the file imports path under.
func (c *checker) pkgCall(expr ast.Expr, path string, funcs ...string) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	return ok && c.pkgSel(call.Fun, path, funcs...)
}

func (c *checker) pkgSel(expr ast.Expr, path string, names ...string) bool {
	sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && c.imports[pkg.Name] == path && slices.Contains(names, sel.Sel.Name)
}

func (c *checker) decompressCall(expr ast.Expr) bool {
	return slices.ContainsFunc(compressPaths, func(path string) bool { return c.pkgCall(expr, path, "NewReader") })
}

// An assignment records where a name last got its value and what made it.
type assignment struct {
	name   string
	pos    token.Pos
	origin string // "decompress", "csv", "xlsx", "errgroup", "parse", "multipart", or "" for anything else
}

type span struct{ from, to token.Pos }

func inside(spans []span, pos token.Pos) bool {
	return slices.ContainsFunc(spans, func(s span) bool { return s.from <= pos && pos < s.to })
}

type comparison struct {
	name string
	pos  token.Pos
}

// funcFacts is what one function, closures included, says about its names.
type funcFacts struct {
	assignments []assignment
	loops       []span
	handlers    []span
	requests    map[string]bool // names of *http.Request parameters
	limited     map[string]bool // names SetLimit is called on
	comparisons []comparison
}

// originAt is the origin of name's last assignment before pos, and where it was.
func (f *funcFacts) originAt(name string, pos token.Pos) (string, token.Pos) {
	var last *assignment
	for i := range f.assignments {
		a := &f.assignments[i]
		if a.name == name && a.pos < pos && (last == nil || a.pos > last.pos) {
			last = a
		}
	}
	if last == nil {
		return "", token.NoPos
	}
	return last.origin, last.pos
}

func (c *checker) checkFunc(fn *ast.FuncDecl) {
	facts := c.collect(fn)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GoStmt:
			if inside(facts.handlers, node.Pos()) {
				c.report(node.Pos(), "goroutine-per-request",
					"go statement in an HTTP handler starts a goroutine per request: hand the work to a bounded queue drained by a fixed set of workers")
			}
		case *ast.CallExpr:
			c.checkCall(node, facts)
		}
		return true
	})
}

func (c *checker) collect(fn *ast.FuncDecl) *funcFacts {
	facts := &funcFacts{requests: map[string]bool{}, limited: map[string]bool{}}
	c.addSignature(facts, fn.Type, fn.Body)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncLit:
			c.addSignature(facts, node.Type, node.Body)
		case *ast.ForStmt:
			facts.loops = append(facts.loops, span{node.Body.Pos(), node.Body.End()})
		case *ast.RangeStmt:
			facts.loops = append(facts.loops, span{node.Body.Pos(), node.Body.End()})
		case *ast.AssignStmt:
			names := make([]*ast.Ident, len(node.Lhs))
			for i, lhs := range node.Lhs {
				names[i], _ = lhs.(*ast.Ident)
			}
			facts.assignments = append(facts.assignments, c.assignments(node.Pos(), names, node.Rhs, nil)...)
		case *ast.ValueSpec:
			facts.assignments = append(facts.assignments, c.assignments(node.Pos(), node.Names, node.Values, node.Type)...)
		case *ast.BinaryExpr:
			if !slices.Contains([]token.Token{token.LSS, token.LEQ, token.GTR, token.GEQ}, node.Op) {
				break
			}
			for _, side := range []ast.Expr{node.X, node.Y} {
				if ident, ok := unconvert(side).(*ast.Ident); ok {
					facts.comparisons = append(facts.comparisons, comparison{ident.Name, node.Pos()})
				}
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "SetLimit" {
				if ident, ok := sel.X.(*ast.Ident); ok {
					facts.limited[ident.Name] = true
				}
			}
		}
		return true
	})
	return facts
}

// assignments pairs names with the values an assignment or declaration gives
// them: one value per name, or a multi-value call whose first result is the
// one classified. A name that is nil or "_" is skipped.
func (c *checker) assignments(pos token.Pos, names []*ast.Ident, values []ast.Expr, typ ast.Expr) []assignment {
	var out []assignment
	for i, ident := range names {
		if ident == nil || ident.Name == "_" {
			continue
		}
		origin := ""
		switch {
		case len(values) == len(names):
			origin = c.origin(values[i])
		case len(values) == 1 && i == 0:
			origin = c.origin(values[0])
		case len(values) == 0 && c.errgroupType(typ):
			origin = "errgroup"
		}
		out = append(out, assignment{ident.Name, pos, origin})
	}
	return out
}

// addSignature records the *http.Request parameters of a function and, when
// it also takes an http.ResponseWriter, its body as a handler.
func (c *checker) addSignature(facts *funcFacts, typ *ast.FuncType, body *ast.BlockStmt) {
	writer, request := false, false
	for _, field := range typ.Params.List {
		if c.pkgSel(field.Type, "net/http", "ResponseWriter") {
			writer = true
			continue
		}
		star, ok := field.Type.(*ast.StarExpr)
		if !ok || !c.pkgSel(star.X, "net/http", "Request") {
			continue
		}
		request = true
		for _, name := range field.Names {
			facts.requests[name.Name] = true
		}
	}
	if writer && request {
		facts.handlers = append(facts.handlers, span{body.Pos(), body.End()})
	}
}

func (c *checker) errgroupType(expr ast.Expr) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	return expr != nil && c.pkgSel(expr, "golang.org/x/sync/errgroup", "Group")
}

// origin classifies the expression a name is assigned from.
func (c *checker) origin(expr ast.Expr) string {
	if expr == nil {
		return ""
	}
	expr = ast.Unparen(expr)
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}
	switch {
	case c.decompressCall(expr):
		return "decompress"
	case c.pkgCall(expr, "encoding/csv", "NewReader"):
		return "csv"
	case c.pkgCall(expr, "github.com/xuri/excelize/v2", "OpenFile", "OpenReader", "NewFile"):
		return "xlsx"
	case c.pkgCall(expr, "golang.org/x/sync/errgroup", "WithContext"):
		return "errgroup"
	case c.pkgCall(expr, "strconv", "Atoi", "ParseInt", "ParseUint"):
		return "parse"
	}
	// By method name: a handler gets the reader from (*http.Request).MultipartReader
	// and imports no mime/multipart.
	if call, ok := expr.(*ast.CallExpr); ok && len(call.Args) == 0 {
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "NextPart" || sel.Sel.Name == "NextRawPart") {
			return "multipart"
		}
	}
	if lit, ok := expr.(*ast.CompositeLit); ok && c.errgroupType(lit.Type) {
		return "errgroup"
	}
	if call, ok := expr.(*ast.CallExpr); ok && len(call.Args) == 1 && isBuiltin(call.Fun, "new") && c.errgroupType(call.Args[0]) {
		return "errgroup"
	}
	return ""
}

// unconvert strips parentheses and integer conversions: int(n) is n.
func unconvert(expr ast.Expr) ast.Expr {
	for {
		expr = ast.Unparen(expr)
		call, ok := expr.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return expr
		}
		fun, ok := call.Fun.(*ast.Ident)
		if !ok || !slices.Contains([]string{"int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr"}, fun.Name) {
			return expr
		}
		expr = call.Args[0]
	}
}

func (c *checker) checkCall(call *ast.CallExpr, facts *funcFacts) {
	switch {
	case c.pkgSel(call.Fun, "io", "ReadAll") && len(call.Args) == 1:
		c.checkReadAll(call, facts)
	case c.pkgSel(call.Fun, "github.com/xuri/excelize/v2", "OpenFile", "OpenReader") && len(call.Args) > 0:
		if !c.hasUnzipLimit(call.Args[1:]) {
			c.report(call.Pos(), "xlsx-unzip-limit",
				"workbook opened without excelize.Options{UnzipSizeLimit: …}: the default allows 16 GB unzipped")
		}
	case isBuiltin(call.Fun, "make") && len(call.Args) > 1:
		for _, size := range call.Args[1:] {
			c.checkMakeSize(call, size, facts)
		}
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	receiver := ast.Unparen(sel.X)
	ident, named := receiver.(*ast.Ident)
	origin := c.origin(receiver)
	if named {
		origin, _ = facts.originAt(ident.Name, call.Pos())
	}
	switch {
	case sel.Sel.Name == "ReadAll" && len(call.Args) == 0 && origin == "csv":
		c.report(call.Pos(), "csv-readall",
			"csv.Reader.ReadAll holds every row in memory: Read in a loop that stops at the row cap")
	case sel.Sel.Name == "GetRows" && origin == "xlsx":
		c.report(call.Pos(), "xlsx-getrows",
			"GetRows returns every row up to the last filled one: iterate Rows and stop at the row cap")
	case sel.Sel.Name == "Close" && len(call.Args) == 0 && origin == "multipart":
		c.report(call.Pos(), "multipart-part-close",
			"Close reads the rest of the part, past any limit, and releases nothing: remove the call. Before you change the limit logic, read go-security references/RESOURCES.md, Decoder bounds")
	case sel.Sel.Name == "Go" && origin == "errgroup" && named && !facts.limited[ident.Name] && inside(facts.loops, call.Pos()):
		c.report(call.Pos(), "errgroup-unbounded",
			"errgroup Go in a loop with no SetLimit on the group starts one goroutine per element: call SetLimit(n) before the loop")
	}
}

func (c *checker) checkReadAll(call *ast.CallExpr, facts *funcFacts) {
	arg := ast.Unparen(call.Args[0])
	if sel, ok := arg.(*ast.SelectorExpr); ok && sel.Sel.Name == "Body" {
		// A handler's own request body is capped by middleware the syntax
		// does not show; go-http's Middleware section owns that rule.
		if ident, ok := sel.X.(*ast.Ident); ok && facts.requests[ident.Name] {
			return
		}
		c.report(call.Pos(), "readall-response-body",
			"io.ReadAll reads the whole body: read io.LimitReader(body, limit+1) and reject a result longer than limit")
		return
	}
	decompressed := c.decompressCall(arg)
	if ident, ok := arg.(*ast.Ident); ok {
		origin, _ := facts.originAt(ident.Name, call.Pos())
		decompressed = origin == "decompress"
	}
	if decompressed {
		c.report(call.Pos(), "readall-decompressed",
			"io.ReadAll reads the whole decompressed stream, which a small body can expand without limit: read io.LimitReader(zr, limit+1) and reject a result longer than limit")
	}
}

func (c *checker) checkMakeSize(call *ast.CallExpr, size ast.Expr, facts *funcFacts) {
	ident, ok := unconvert(size).(*ast.Ident)
	if !ok {
		return
	}
	origin, parsed := facts.originAt(ident.Name, call.Pos())
	if origin != "parse" {
		return
	}
	if slices.ContainsFunc(facts.comparisons, func(cmp comparison) bool {
		return cmp.name == ident.Name && parsed < cmp.pos && cmp.pos < call.Pos()
	}) {
		return
	}
	c.report(call.Pos(), "make-unchecked-size",
		fmt.Sprintf("make sized by %s, parsed by strconv with no range check before it: check 0 < %s <= max first", ident.Name, ident.Name))
}

// hasUnzipLimit reports whether the options of an excelize open call set
// UnzipSizeLimit. An options value that is not a literal is given the benefit
// of the doubt: the syntax cannot see what it holds.
func (c *checker) hasUnzipLimit(opts []ast.Expr) bool {
	for _, opt := range opts {
		opt = ast.Unparen(opt)
		if unary, ok := opt.(*ast.UnaryExpr); ok && unary.Op == token.AND {
			opt = unary.X
		}
		lit, ok := opt.(*ast.CompositeLit)
		if !ok || !c.pkgSel(lit.Type, "github.com/xuri/excelize/v2", "Options") {
			return true
		}
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "UnzipSizeLimit" {
					return true
				}
			}
		}
	}
	return false
}

func isBuiltin(fun ast.Expr, name string) bool {
	ident, ok := fun.(*ast.Ident)
	return ok && ident.Name == name
}

func findGoFiles(target string) ([]string, error) {
	info, err := os.Stat(target)
	if err == nil {
		if !info.IsDir() {
			if strings.HasSuffix(target, ".go") && !strings.HasSuffix(target, "_test.go") {
				return []string{target}, nil
			}
			return nil, nil
		}
		return walkGoFiles(target)
	}
	if dir, ok := strings.CutSuffix(target, "/..."); ok {
		if dir == "" {
			dir = "."
		}
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return walkGoFiles(dir)
		}
	}
	return nil, fmt.Errorf("path not found: %s", target)
}

// walkGoFiles returns the non-test Go files beneath root, skipping what
// go ./... skips: vendor, testdata, names that begin with "." or "_", nested
// modules, and directories the module's ignore directives name.
func walkGoFiles(root string) ([]string, error) {
	var files []string
	modRoot, ignores := moduleIgnores(root)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != root && ignored(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != root && outsideModule(modRoot, ignores, path) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	slices.Sort(files)
	return files, err
}

// moduleIgnores finds the go.mod at or above root and returns its directory
// and its ignore directives, which go ./... also leaves out.
func moduleIgnores(root string) (string, []string) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return "", nil
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			return dir, parseIgnores(string(data))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}

func parseIgnores(gomod string) []string {
	var patterns []string
	inBlock := false
	for line := range strings.Lines(gomod) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		switch {
		case inBlock && len(fields) == 1 && fields[0] == ")":
			inBlock = false
		case inBlock && len(fields) == 1:
			patterns = append(patterns, strings.Trim(fields[0], "\"`"))
		case len(fields) == 2 && fields[0] == "ignore" && fields[1] == "(":
			inBlock = true
		case len(fields) == 2 && fields[0] == "ignore":
			patterns = append(patterns, strings.Trim(fields[1], "\"`"))
		}
	}
	return patterns
}

// outsideModule reports a directory below the walk root that go ./... does
// not enter: one holding its own go.mod, or one an ignore directive names
// ("./x" from the module root, "x" anywhere in it).
func outsideModule(modRoot string, ignores []string, dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return true
	}
	if modRoot == "" || len(ignores) == 0 {
		return false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(modRoot, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	rel = "/" + filepath.ToSlash(rel) + "/"
	for _, pattern := range ignores {
		anchored, relative := strings.CutPrefix(pattern, "./")
		anchored = "/" + strings.Trim(filepath.ToSlash(anchored), "/") + "/"
		if relative && strings.HasPrefix(rel, anchored) || !relative && strings.Contains(rel, anchored) {
			return true
		}
	}
	return false
}

// ignored reports a directory or file name that go ./... leaves out
// (go help packages).
func ignored(name string) bool {
	return name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

func parseArgs(args []string) (options, error) {
	opts := options{target: "."}
	var positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			opts.jsonOutput = true
		case arg == "--limit" || strings.HasPrefix(arg, "--limit="):
			value, ok := strings.CutPrefix(arg, "--limit=")
			if !ok {
				if i+1 >= len(args) {
					return opts, errors.New("--limit requires a number")
				}
				i++
				value = args[i]
			}
			limit, err := strconv.Atoi(value)
			if err != nil || limit < 0 {
				return opts, fmt.Errorf("--limit must be a non-negative integer, got: %s", value)
			}
			opts.limit = limit
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown option: %s", arg)
		default:
			positionals = append(positionals, arg)
		}
	}
	if len(positionals) > 1 {
		return opts, errors.New("expected at most one path")
	}
	if len(positionals) == 1 {
		opts.target = positionals[0]
	}
	return opts, nil
}
