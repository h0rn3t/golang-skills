// Command security-map будує security graph Go-модуля для глибокого аудиту:
// входи (HTTP, gRPC, Temporal, CLI, consumers, cron), middleware, sink-и,
// build constraints і синтаксичні ребра викликів, плюс перелік поверхонь,
// яких граф не покриває. Це не повний call graph і не taint-аналіз: межі
// названо у власному виводі. Його збирає і запускає security-map.sh; лише
// стандартна бібліотека.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	exitClean    = 0
	exitFindings = 1
	exitUsage    = 2
)

type node struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Type      string   `json:"type"`
	Name      string   `json:"name"`
	Symbol    string   `json:"symbol,omitempty"`
	Handler   string   `json:"handler,omitempty"`
	Framework string   `json:"framework,omitempty"`
	Wrappers  []string `json:"wrappers,omitempty"`
	File      string   `json:"file"`
	Line      int      `json:"line"`
	Variants  []string `json:"variants,omitempty"`
	Excluded  []string `json:"excluded,omitempty"`
	Generated bool     `json:"generated,omitempty"`
}

type edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type gap struct {
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Symbol string `json:"symbol,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type graph struct {
	Status          string   `json:"status,omitempty"`
	Modules         []string `json:"modules"`
	Variant         string   `json:"variant"`
	Tags            []string `json:"tags"`
	Nodes           []node   `json:"nodes"`
	Edges           []edge   `json:"edges"`
	Unresolved      []gap    `json:"unresolved"`
	Limits          []string `json:"limits"`
	TotalNodes      int      `json:"total_nodes"`
	TotalEdges      int      `json:"total_edges"`
	TotalUnresolved int      `json:"total_unresolved"`
	Truncated       bool     `json:"truncated"`
}

// staticLimits — чого граф не бачить за побудовою; звіт аудиту переносить їх
// поруч із coverage, а не замість нього.
var staticLimits = []string{
	"call edges are syntactic: a call through an interface with no single implementation in the module, a function value, or reflection is listed under unresolved, not followed",
	"interfaces declared outside the module (http.Handler, io.Writer) are not followed into the module's implementations",
	"a call inside a function literal belongs to the function that contains it",
	"route prefixes from Group, Route, and Mount are not joined to the routes registered inside them",
	"files excluded from this build variant are scanned for entries, middleware, and sinks, not for call edges",
	"generated files are read like any other; go generate is never run, so code it would create is not in the graph",
	"no data flow: a sink node says the operation exists, not that input reaches it",
}

// listed — поля go list, які читає скрипт.
type listed struct {
	ImportPath     string
	Dir            string
	GoFiles        []string
	CgoFiles       []string
	IgnoredGoFiles []string
	Export         string
	DepOnly        bool
	Module         *struct{ Path string }
	Error          *struct{ Err string }
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("security-map", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	limit := flags.Int("limit", 0, "")
	tags := flags.String("tags", "", "")
	if err := flags.Parse(args); err != nil || *limit < 0 || flags.NArg() > 1 {
		fmt.Fprintln(stderr, "error: usage: security-map.sh [--json] [--limit N] [-tags a,b] [path]; see --help")
		return exitUsage
	}
	g, err := build(cmp.Or(flags.Arg(0), "."), *tags)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	g.TotalNodes, g.TotalEdges, g.TotalUnresolved = len(g.Nodes), len(g.Edges), len(g.Unresolved)
	if *limit > 0 {
		g.Truncated = len(g.Nodes) > *limit || len(g.Edges) > *limit || len(g.Unresolved) > *limit
		g.Nodes = g.Nodes[:min(len(g.Nodes), *limit)]
		g.Edges = g.Edges[:min(len(g.Edges), *limit)]
		g.Unresolved = g.Unresolved[:min(len(g.Unresolved), *limit)]
	}
	if *asJSON {
		data, err := json.Marshal(g)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return exitUsage
		}
		fmt.Fprintf(stdout, "%s\n", data)
	} else {
		printGraph(stdout, g)
	}
	if g.TotalUnresolved > 0 {
		return exitFindings
	}
	return exitClean
}

func printGraph(w io.Writer, g graph) {
	if g.Status == "no_go_files" {
		fmt.Fprintln(w, "No Go files to map.")
		return
	}
	fmt.Fprintf(w, "security graph (variant %s): %d node(s), %d call edge(s), %d unresolved surface(s)\n", g.Variant, g.TotalNodes, g.TotalEdges, g.TotalUnresolved)
	for _, n := range g.Nodes {
		line := fmt.Sprintf("  %-16s %-18s %s  %s:%d", n.Kind, n.Type, n.Name, n.File, n.Line)
		if n.Handler != "" {
			line += "  -> " + n.Handler
		}
		if len(n.Excluded) > 0 {
			line += fmt.Sprintf("  (only in %s; not in %s)", strings.Join(n.Variants, ", "), strings.Join(n.Excluded, ", "))
		}
		fmt.Fprintln(w, line)
	}
	if g.TotalUnresolved > 0 {
		fmt.Fprintln(w, "unresolved — surfaces this graph does not cover; list them in the audit report:")
	}
	for _, u := range g.Unresolved {
		fmt.Fprintf(w, "  %-20s %s:%d  %s\n", u.Kind, u.File, u.Line, u.Detail)
	}
	if g.Truncated {
		fmt.Fprintln(w, "… lists cut by --limit; the totals above are complete")
	}
	fmt.Fprintln(w, "limits:")
	for _, l := range g.Limits {
		fmt.Fprintf(w, "  - %s\n", l)
	}
}

// scanner тримає стан одного запуску.
type scanner struct {
	root    string
	variant string
	fset    *token.FileSet
	// module — import paths пакетів у межах сканування.
	module map[string]bool
	// funcs — оголошені функції модуля за FullName; methods — ті самі методи
	// за коротким ім'ям, для пакетів без повної типової інформації.
	funcs   map[string]bool
	methods map[string][]string
	// named — іменовані неінтерфейсні типи модуля, серед яких шукається
	// єдина реалізація інтерфейсу.
	named    []*types.TypeName
	g        graph
	edgeSeen map[[2]string]bool
}

type loadedPackage struct {
	listed
	files    []*ast.File // у цьому варіанті збірки
	excluded []*ast.File
	info     *types.Info
}

func build(target, tags string) (graph, error) {
	root, err := filepath.Abs(target)
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return graph{}, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return graph{}, fmt.Errorf("%s is not a directory", target)
	}
	s := &scanner{
		root: root, variant: "default", fset: token.NewFileSet(),
		module: map[string]bool{}, funcs: map[string]bool{}, methods: map[string][]string{}, edgeSeen: map[[2]string]bool{},
		g: graph{Modules: []string{}, Tags: []string{}, Nodes: []node{}, Edges: []edge{}, Unresolved: []gap{}, Limits: slices.Clone(staticLimits)},
	}
	if tags != "" {
		s.g.Tags = strings.FieldsFunc(tags, func(r rune) bool { return r == ',' || r == ' ' })
		s.variant = "tags:" + strings.Join(s.g.Tags, ",")
	}
	s.g.Variant = s.variant
	if !hasGoFile(root) {
		s.g.Status = "no_go_files"
		return s.g, nil
	}
	pkgs, exports, err := goList(root, tags)
	if err != nil {
		return graph{}, err
	}
	for _, p := range s.load(pkgs, exports) {
		s.scan(p)
	}
	s.finish()
	return s.g, nil
}

func hasGoFile(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error { // помилка обходу — це «файлів не знайдено»
		if err != nil || found {
			return fs.SkipAll
		}
		name := d.Name()
		if d.IsDir() && path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor" || name == "testdata") {
			return filepath.SkipDir
		}
		found = !d.IsDir() && strings.HasSuffix(name, ".go")
		return nil
	})
	return found
}

// goList повертає пакети в межах root у порядку залежностей і файли export
// data для всього, що вони імпортують. Мережі не торкається: залежність, якої
// немає в кеші модулів, лишає пакет із неповними типами.
func goList(root, tags string) (pkgs []listed, exports map[string]string, err error) {
	args := []string{"list", "-e", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,CgoFiles,IgnoredGoFiles,Export,DepOnly,Module,Error"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	exports = map[string]string{}
	reason, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p listed
		if err := dec.Decode(&p); err != nil {
			return nil, nil, fmt.Errorf("go list: unreadable output: %w", err)
		}
		if p.Export != "" {
			exports[p.ImportPath] = p.Export
		}
		// Шаблон, що не знайшов пакета (каталог поза модулем), приходить як
		// запис без каталогу з помилкою: це причина, а не пакет.
		if p.Dir == "" && p.Error != nil {
			reason = cmp.Or(reason, p.Error.Err)
			continue
		}
		if !p.DepOnly {
			pkgs = append(pkgs, p)
		}
	}
	if len(pkgs) == 0 {
		return nil, nil, fmt.Errorf("go list loaded no package in %s: %s", root, cmp.Or(reason, fmt.Sprint(runErr)))
	}
	return pkgs, exports, nil
}

// moduleImporter віддає вже перевірені пакети модуля, щоб тип з одного пакета
// був тим самим об'єктом в іншому; решту читає з export data.
type moduleImporter struct {
	checked map[string]*types.Package
	deps    types.Importer
}

func (m moduleImporter) Import(path string) (*types.Package, error) {
	if pkg := m.checked[path]; pkg != nil {
		return pkg, nil
	}
	return m.deps.Import(path)
}

func (s *scanner) load(pkgs []listed, exports map[string]string) []*loadedPackage {
	imp := moduleImporter{checked: map[string]*types.Package{}, deps: importer.ForCompiler(s.fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exports[path]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})}
	modules := map[string]bool{}
	var loaded []*loadedPackage
	for _, p := range pkgs {
		s.module[p.ImportPath] = true
		if p.Module != nil {
			modules[p.Module.Path] = true
		}
		if p.Error != nil {
			detail, _, _ := strings.Cut(p.Error.Err, "\n")
			s.g.Limits = append(s.g.Limits, fmt.Sprintf("package %s did not load cleanly: %s", p.ImportPath, detail))
		}
		lp := &loadedPackage{listed: p}
		lp.files = s.parse(p.Dir, append(slices.Clone(p.GoFiles), p.CgoFiles...))
		lp.excluded = s.parse(p.Dir, p.IgnoredGoFiles)
		lp.info = &types.Info{
			Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
			Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
		typeErrors := 0
		conf := types.Config{Importer: imp, FakeImportC: true, Error: func(error) { typeErrors++ }}
		pkg, _ := conf.Check(p.ImportPath, s.fset, lp.files, lp.info) // помилки пораховано в typeErrors; часткова info придатна
		if pkg != nil {
			imp.checked[p.ImportPath] = pkg
			for _, name := range pkg.Scope().Names() {
				if tn, ok := pkg.Scope().Lookup(name).(*types.TypeName); ok && !tn.IsAlias() && !types.IsInterface(tn.Type()) {
					s.named = append(s.named, tn)
				}
			}
		}
		if typeErrors > 0 {
			s.g.Limits = append(s.g.Limits, fmt.Sprintf("package %s: %d type error(s), so some calls there are resolved by name only", p.ImportPath, typeErrors))
		}
		for _, file := range lp.files {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					symbol := s.declSymbol(lp, fn)
					s.funcs[symbol] = true
					if fn.Recv != nil {
						s.methods[fn.Name.Name] = append(s.methods[fn.Name.Name], symbol)
					}
				}
			}
		}
		loaded = append(loaded, lp)
	}
	s.g.Modules = slices.Sorted(maps.Keys(modules))
	return loaded
}

func (s *scanner) parse(dir string, names []string) []*ast.File {
	var files []*ast.File
	for _, name := range names {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(s.fset, filepath.Join(dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
		if file == nil {
			s.g.Limits = append(s.g.Limits, fmt.Sprintf("%s was not parsed: %v", s.rel(filepath.Join(dir, name)), err))
			continue
		}
		files = append(files, file)
	}
	return files
}

func (s *scanner) rel(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if rel, err := filepath.Rel(s.root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

// declSymbol називає функцію так само, як types.Func.FullName, і тоді, коли
// типова інформація для неї неповна.
func (s *scanner) declSymbol(p *loadedPackage, fn *ast.FuncDecl) string {
	if obj, ok := p.info.Defs[fn.Name].(*types.Func); ok {
		return obj.FullName()
	}
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return p.ImportPath + "." + fn.Name.Name
	}
	recv, pointer := fn.Recv.List[0].Type, ""
	if star, ok := recv.(*ast.StarExpr); ok {
		recv, pointer = star.X, "*"
	}
	if index, ok := recv.(*ast.IndexExpr); ok {
		recv = index.X
	}
	return fmt.Sprintf("(%s%s.%s).%s", pointer, p.ImportPath, types.ExprString(recv), fn.Name.Name)
}

func (s *scanner) finish() {
	slices.SortFunc(s.g.Nodes, func(a, b node) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	for i := range s.g.Nodes {
		s.g.Nodes[i].ID = "N" + strconv.Itoa(i+1)
	}
	slices.SortFunc(s.g.Edges, func(a, b edge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	slices.SortFunc(s.g.Unresolved, func(a, b gap) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind))
	})
}

// ---- обхід файлу ----

// frameworks — префікси import path роутерів, чиї реєстрації скрипт читає.
var frameworks = []struct{ prefix, name string }{
	{"github.com/go-chi/chi", "chi"},
	{"github.com/gin-gonic/gin", "gin"},
	{"github.com/labstack/echo", "echo"},
	{"github.com/gofiber/fiber", "fiber"},
	{"github.com/gorilla/mux", "gorilla/mux"},
	{"net/http", "net/http"},
}

func frameworkOf(path string) string {
	for _, f := range frameworks {
		if path == f.prefix || strings.HasPrefix(path, f.prefix+"/") {
			return f.name
		}
	}
	return ""
}

// routeVerbs — методи реєстрації маршруту і HTTP-метод, який вони задають.
var routeVerbs = map[string]string{
	"Handle": "", "HandleFunc": "", "Method": "", "MethodFunc": "", "Add": "", "Match": "", "Mount": "MOUNT",
	"Get": "GET", "Post": "POST", "Put": "PUT", "Patch": "PATCH", "Delete": "DELETE", "Head": "HEAD", "Options": "OPTIONS",
	"GET": "GET", "POST": "POST", "PUT": "PUT", "PATCH": "PATCH", "DELETE": "DELETE", "HEAD": "HEAD", "OPTIONS": "OPTIONS",
	"Any": "ANY", "All": "ANY",
}

// strongRegistrations — імена, які без типів і без літерала маршруту все ще
// досить певно означають реєстрацію в пакеті, що імпортує роутер.
var strongRegistrations = []string{"Handle", "HandleFunc", "MethodFunc", "Mount", "GET", "POST", "PUT", "PATCH", "DELETE"}

var routePattern = regexp.MustCompile(`^(?:[A-Z]+ )?[^ ]*/`)

var grpcRegister = regexp.MustCompile(`^Register(\w+)Server$`)

// qualifiedSinks — функції пакетів, виклик яких є чутливою операцією.
var qualifiedSinks = map[string]struct {
	kind  string
	names []string
}{
	"os/exec":       {"exec", []string{"Command", "CommandContext"}},
	"os":            {"file", []string{"Open", "OpenFile", "OpenRoot", "Create", "ReadFile", "WriteFile", "ReadDir", "Remove", "RemoveAll", "Rename", "Mkdir", "MkdirAll", "Symlink", "Chmod"}},
	"net/http":      {"http-client", []string{"Get", "Post", "PostForm", "Head", "NewRequest", "NewRequestWithContext"}},
	"html/template": {"template", []string{"HTML", "HTMLAttr", "JS", "JSStr", "CSS", "URL", "Srcset"}},
	"net":           {"network", []string{"Dial", "DialTimeout", "DialTCP", "DialUDP"}},
	"unsafe":        {"unsafe", []string{"Pointer", "Add", "Slice", "String", "StringData", "SliceData"}},
}

// storePackages і storeMethods — виклики до бази: пакет receiver і методи,
// що виконують запит.
var storePackages = []string{"database/sql", "github.com/jackc/pgx", "github.com/jmoiron/sqlx", "gorm.io/gorm"}

var storeMethods = []string{
	"Query", "QueryContext", "QueryRow", "QueryRowContext", "Exec", "ExecContext", "Prepare", "PrepareContext",
	"Queryx", "QueryxContext", "QueryRowx", "QueryRowxContext", "NamedExec", "NamedQuery", "SendBatch", "CopyFrom", "Raw",
}

func hasPrefixPath(path string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return path == p || strings.HasPrefix(path, p+"/") })
}

type fileScan struct {
	s         *scanner
	p         *loadedPackage
	file      *ast.File
	rel       string
	imports   map[string]string // локальне ім'я -> import path
	edges     bool              // файл входить у цей варіант збірки
	variants  []string
	excluded  []string
	generated bool
	// framework — роутер, який імпортує пакет; для викликів без типів.
	framework   string
	storeImport bool
}

func (s *scanner) scan(p *loadedPackage) {
	all := slices.Concat(p.files, p.excluded)
	framework, storeImport := "", false
	for _, file := range all {
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value) // парсер уже прийняв літерал
			if framework == "" || framework == "net/http" {
				framework = cmp.Or(frameworkOf(path), framework)
			}
			storeImport = storeImport || hasPrefixPath(path, storePackages)
		}
	}
	for i, file := range all {
		f := &fileScan{
			s: s, p: p, file: file, rel: s.rel(s.fset.Position(file.Package).Filename), imports: map[string]string{},
			edges: i < len(p.files), generated: ast.IsGenerated(file), framework: framework, storeImport: storeImport,
		}
		f.constraint()
		for _, spec := range file.Imports {
			path, _ := strconv.Unquote(spec.Path.Value) // те саме
			name := path[strings.LastIndex(path, "/")+1:]
			if spec.Name != nil {
				name = spec.Name.Name
			}
			f.imports[name] = path
			if path == "C" {
				f.add(node{Kind: "sink", Type: "cgo", Name: `import "C"`}, spec.Pos(), "")
			}
		}
		for _, decl := range file.Decls {
			enclosing := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = s.declSymbol(p, fn)
				if fn.Name.Name == "main" && fn.Recv == nil && file.Name.Name == "main" {
					f.add(node{Kind: "entry", Type: "cli", Name: "main " + filepath.ToSlash(filepath.Dir(f.rel)), Handler: enclosing}, fn.Pos(), enclosing)
				}
			}
			f.walk(decl, enclosing)
		}
	}
}

// constraint записує build constraint файлу. Вузол із файлу поза поточним
// варіантом отримує варіанти, у які він входить, і той, у який не входить.
func (f *fileScan) constraint() {
	expr := ""
	for _, group := range f.file.Comments {
		if group.Pos() >= f.file.Package {
			break
		}
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) {
				if parsed, err := constraint.Parse(c.Text); err == nil {
					expr = parsed.String()
				}
			}
		}
	}
	if expr == "" && !f.edges {
		expr = "file name " + filepath.Base(f.rel)
	}
	if expr == "" {
		return
	}
	f.variants = []string{expr}
	if !f.edges {
		f.excluded = []string{f.s.variant}
	}
	f.add(node{Kind: "build-constraint", Type: "go:build", Name: expr}, f.file.Package, "")
}

func (f *fileScan) add(n node, pos token.Pos, symbol string) {
	n.File, n.Line, n.Symbol = f.rel, f.s.fset.Position(pos).Line, symbol
	n.Variants, n.Excluded, n.Generated = f.variants, f.excluded, f.generated
	f.s.g.Nodes = append(f.s.g.Nodes, n)
}

func (f *fileScan) gap(kind string, pos token.Pos, symbol, detail string) {
	f.s.g.Unresolved = append(f.s.g.Unresolved, gap{Kind: kind, File: f.rel, Line: f.s.fset.Position(pos).Line, Symbol: symbol, Detail: detail})
}

func (f *fileScan) walk(root ast.Node, enclosing string) {
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			inLoop := slices.ContainsFunc(stack, func(parent ast.Node) bool {
				switch parent.(type) {
				case *ast.RangeStmt, *ast.ForStmt:
					return true
				}
				return false
			})
			f.call(n, enclosing, inLoop)
		case *ast.CompositeLit:
			f.cobraCommand(n, enclosing)
		}
		stack = append(stack, n)
		return true
	})
}

// callee — що відомо про ціль виклику.
type callee struct {
	name     string
	ident    *ast.Ident
	pkg      string // import path, коли виклик кваліфіковано пакетом
	recv     ast.Expr
	recvPkg  string // пакет іменованого типу receiver, коли типи його знають
	recvType string
}

func (f *fileScan) callee(call *ast.CallExpr) (callee, bool) {
	fun := ast.Unparen(call.Fun)
	switch index := fun.(type) {
	case *ast.IndexExpr:
		fun = index.X
	case *ast.IndexListExpr:
		fun = index.X
	}
	switch fun := fun.(type) {
	case *ast.Ident:
		return callee{name: fun.Name, ident: fun}, true
	case *ast.SelectorExpr:
		c := callee{name: fun.Sel.Name, ident: fun.Sel}
		if x, ok := fun.X.(*ast.Ident); ok {
			if pkgName, ok := f.p.info.Uses[x].(*types.PkgName); ok {
				c.pkg = pkgName.Imported().Path()
				return c, true
			}
			// Без типів: ім'я імпорту, яке ніщо в пакеті не перекрило.
			if path, ok := f.imports[x.Name]; ok && (!f.edges || f.p.info.Uses[x] == nil) {
				c.pkg = path
				return c, true
			}
		}
		c.recv = fun.X
		if tv, ok := f.p.info.Types[fun.X]; ok && tv.Type != nil {
			t := types.Unalias(tv.Type)
			if ptr, ok := t.Underlying().(*types.Pointer); ok {
				t = types.Unalias(ptr.Elem())
			}
			if named, ok := t.(*types.Named); ok && named.Obj().Pkg() != nil {
				c.recvPkg, c.recvType = named.Obj().Pkg().Path(), named.Obj().Name()
			}
		}
		return c, true
	}
	return callee{}, false
}

func (f *fileScan) call(call *ast.CallExpr, enclosing string, inLoop bool) {
	c, ok := f.callee(call)
	if !ok {
		return
	}
	f.sink(c, call, enclosing)
	if !f.route(c, call, enclosing, inLoop) {
		f.otherEntry(c, call, enclosing, inLoop)
	}
	if f.edges && enclosing != "" {
		f.edge(c, call, enclosing)
	}
}

func (f *fileScan) text(expr ast.Expr) string { return types.ExprString(expr) }

// stringValue — значення рядкового літерала або константи.
func (f *fileScan) stringValue(expr ast.Expr) (string, bool) {
	if lit, ok := ast.Unparen(expr).(*ast.BasicLit); ok && lit.Kind == token.STRING {
		value, err := strconv.Unquote(lit.Value)
		return value, err == nil
	}
	if tv, ok := f.p.info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	return "", false
}

var httpMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE"}

func (f *fileScan) httpMethod(expr ast.Expr) (string, bool) {
	if value, ok := f.stringValue(expr); ok {
		return value, slices.Contains(httpMethods, value)
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		method := strings.ToUpper(strings.TrimPrefix(sel.Sel.Name, "Method"))
		return method, strings.HasPrefix(sel.Sel.Name, "Method") && slices.Contains(httpMethods, method)
	}
	return "", false
}

// handlerRef знімає обгортки з аргументу-обробника: auth(logged(h)) дає h і
// [auth logged].
func (f *fileScan) handlerRef(expr ast.Expr) (handler string, wrappers []string) {
	for {
		call, ok := ast.Unparen(expr).(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			break
		}
		if name := f.text(call.Fun); name != "http.HandlerFunc" {
			wrappers = append(wrappers, name)
		}
		expr = call.Args[0]
	}
	var id *ast.Ident
	switch e := ast.Unparen(expr).(type) {
	case *ast.FuncLit:
		return "func literal", wrappers
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	}
	if id != nil {
		if fn, ok := f.p.info.Uses[id].(*types.Func); ok {
			return fn.FullName(), wrappers
		}
	}
	return f.text(expr), wrappers
}

// routerKind — наскільки певно receiver виклику є HTTP-роутером.
type routerKind int

const (
	notRouter       routerKind = iota
	frameworkRouter            // тип відомого роутера або пакетні http.Handle/HandleFunc
	moduleRouter               // тип самого модуля: обгортка над роутером
	unknownReceiver            // типів немає, але пакет імпортує роутер
)

func (f *fileScan) router(c callee) (routerKind, string) {
	framework := frameworkOf(cmp.Or(c.pkg, c.recvPkg))
	switch {
	// У net/http маршрути реєструє лише ServeMux і пакетні Handle/HandleFunc:
	// http.Post чи client.Get — клієнт, а не роутер.
	case framework == "net/http" && c.recvType != "ServeMux" && (c.pkg == "" || (c.name != "Handle" && c.name != "HandleFunc")):
		return notRouter, ""
	case framework != "":
		return frameworkRouter, framework
	case c.recvPkg != "" && f.s.module[c.recvPkg]:
		return moduleRouter, ""
	case c.pkg == "" && c.recvPkg == "" && c.recv != nil && f.framework != "":
		return unknownReceiver, f.framework
	}
	return notRouter, ""
}

// route розпізнає реєстрацію HTTP-маршруту і middleware. Маршрут, якого не
// видно як літерал, — поверхня поза графом, а не вхід із вигаданою назвою.
func (f *fileScan) route(c callee, call *ast.CallExpr, enclosing string, inLoop bool) bool {
	kind, framework := f.router(c)
	if kind == notRouter {
		return false
	}
	if c.name == "Use" || c.name == "With" {
		if kind == moduleRouter || (kind == unknownReceiver && framework == "net/http") {
			return false
		}
		for _, arg := range call.Args {
			f.add(node{Kind: "middleware", Type: "http-middleware", Name: f.text(arg), Framework: framework}, arg.Pos(), enclosing)
		}
		return true
	}
	verb, ok := routeVerbs[c.name]
	if !ok || len(call.Args) < 2 {
		return false
	}
	args := call.Args
	if method, ok := f.httpMethod(args[0]); ok && len(args) >= 3 {
		verb, args = method, args[1:]
	}
	pattern, literal := f.stringValue(args[0])
	looksRoute := literal && routePattern.MatchString(pattern)
	// Без певного роутера вистачає лише маршруту-літерала або, для невідомого
	// receiver, імені, що майже завжди означає реєстрацію.
	if kind == moduleRouter && !looksRoute {
		return false
	}
	if kind == unknownReceiver && !looksRoute && (literal || !slices.Contains(strongRegistrations, c.name)) {
		return false
	}
	if !literal {
		gapKind, detail := "dynamic-route", "the route pattern is not a literal: "+f.text(args[0])
		if inLoop {
			gapKind, detail = "table-registration", "routes are registered in a loop from "+f.text(args[0])+"; read the table for the entries"
		}
		f.gap(gapKind, call.Pos(), enclosing, detail)
		return true
	}
	name := pattern
	if verb != "" {
		name = verb + " " + pattern
	}
	handler, wrappers := f.handlerRef(args[len(args)-1])
	for _, before := range args[1 : len(args)-1] {
		wrappers = append(wrappers, f.text(before))
	}
	f.add(node{Kind: "entry", Type: "http", Name: name, Handler: handler, Wrappers: wrappers, Framework: framework}, call.Pos(), enclosing)
	return true
}

// registrations — методи, якими реєструють вхід поза HTTP, і тип входу.
var registrations = map[string]string{
	"RegisterWorkflow": "temporal-workflow", "RegisterWorkflowWithOptions": "temporal-workflow",
	"RegisterActivity": "temporal-activity", "RegisterActivityWithOptions": "temporal-activity",
	"Subscribe": "consumer", "QueueSubscribe": "consumer", "Consume": "consumer", "Receive": "consumer",
	"AddFunc": "cron", "AddJob": "cron",
}

// otherEntry — gRPC, Temporal, consumers черг і cron.
func (f *fileScan) otherEntry(c callee, call *ast.CallExpr, enclosing string, inLoop bool) {
	if grpcRegister.MatchString(c.name) && len(call.Args) == 2 {
		f.add(node{Kind: "entry", Type: "grpc", Name: grpcRegister.FindStringSubmatch(c.name)[1], Handler: f.text(call.Args[1])}, call.Pos(), enclosing)
		return
	}
	if c.pkg == "google.golang.org/grpc" && strings.HasSuffix(c.name, "Interceptor") {
		for _, arg := range call.Args {
			f.add(node{Kind: "middleware", Type: "grpc-interceptor", Name: f.text(arg), Framework: "grpc"}, arg.Pos(), enclosing)
		}
		return
	}
	// Метод receiver-а зі стандартної бібліотеки входом не буває.
	stdlibRecv := c.recvPkg != "" && !strings.Contains(c.recvPkg, ".") && !f.s.module[c.recvPkg]
	if c.recv == nil || stdlibRecv {
		return
	}
	if (c.name == "ReadMessage" || c.name == "FetchMessage") && inLoop {
		f.add(node{Kind: "entry", Type: "consumer", Name: f.text(c.recv), Handler: enclosing}, call.Pos(), enclosing)
		return
	}
	entryType, ok := registrations[c.name]
	if !ok || len(call.Args) == 0 {
		return
	}
	// Temporal називає вхід самою функцією; черга й cron — темою чи розкладом.
	name, handler := f.text(call.Args[0]), call.Args[len(call.Args)-1]
	if entryType == "consumer" || entryType == "cron" {
		name = f.text(c.recv)
		for _, arg := range call.Args {
			if value, ok := f.stringValue(arg); ok {
				name = value
				break
			}
		}
	}
	n := node{Kind: "entry", Type: entryType, Name: name}
	n.Handler, _ = f.handlerRef(handler)
	f.add(n, call.Pos(), enclosing)
}

// cobraCommand читає cobra.Command{Use: ..., RunE: ...}.
func (f *fileScan) cobraCommand(lit *ast.CompositeLit, enclosing string) {
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Command" {
		return
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok || !strings.HasPrefix(f.imports[x.Name], "github.com/spf13/cobra") {
		return
	}
	n := node{Kind: "entry", Type: "cli", Name: "(unnamed command)", Framework: "cobra"}
	for _, element := range lit.Elts {
		kv, ok := element.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		switch f.text(kv.Key) {
		case "Use":
			if use, ok := f.stringValue(kv.Value); ok {
				n.Name, _, _ = strings.Cut(use, " ")
			}
		case "Run", "RunE":
			n.Handler, _ = f.handlerRef(kv.Value)
		}
	}
	f.add(n, lit.Pos(), enclosing)
}

func (f *fileScan) sink(c callee, call *ast.CallExpr, enclosing string) {
	if set, ok := qualifiedSinks[c.pkg]; ok && slices.Contains(set.names, c.name) {
		f.add(node{Kind: "sink", Type: set.kind, Name: f.text(call.Fun)}, call.Pos(), enclosing)
		return
	}
	if c.recv == nil {
		return
	}
	name := f.text(call.Fun)
	switch {
	case slices.Contains(storeMethods, c.name) && (hasPrefixPath(c.recvPkg, storePackages) || (c.recvPkg == "" && f.storeImport)):
		f.add(node{Kind: "sink", Type: "sql", Name: name}, call.Pos(), enclosing)
	case c.recvPkg == "net/http" && c.recvType == "Client":
		f.add(node{Kind: "sink", Type: "http-client", Name: name}, call.Pos(), enclosing)
	case c.recvPkg == "os" && c.recvType == "Root":
		f.add(node{Kind: "sink", Type: "file", Name: name}, call.Pos(), enclosing)
	}
}

// edge записує виклик іншої функції модуля або пояснює, чому ціль невідома.
func (f *fileScan) edge(c callee, call *ast.CallExpr, enclosing string) {
	if c.pkg == "plugin" && c.name == "Open" {
		f.gap("plugin", call.Pos(), enclosing, "plugin.Open loads code the graph cannot read")
		return
	}
	reflective := c.name == "MethodByName" || c.name == "CallSlice" || c.name == "Call"
	if reflective && c.recv != nil && (c.recvPkg == "reflect" || (c.recvPkg == "" && c.name != "Call" && f.imports["reflect"] == "reflect")) {
		f.gap("reflection", call.Pos(), enclosing, f.text(call.Fun)+" picks its target at run time")
		return
	}
	switch obj := f.p.info.Uses[c.ident].(type) {
	case *types.Func:
		f.typedEdge(obj, call, enclosing)
	case *types.Var:
		// Функцію в полі, пакетній змінній чи параметрі підставляє хтось
		// інший. Локальна змінна — замикання цієї ж функції або значення з
		// чужого пакета (cancel від context), і шлях у модулі вона не ховає.
		switch obj.Kind() {
		case types.FieldVar, types.PackageVar, types.ParamVar:
			f.gap("func-value", call.Pos(), enclosing, "call through the function value "+f.text(call.Fun))
		}
	case nil:
		f.namedEdge(c, call, enclosing)
	}
}

func (f *fileScan) typedEdge(fn *types.Func, call *ast.CallExpr, enclosing string) {
	if fn.Pkg() == nil || !f.s.module[fn.Pkg().Path()] {
		return
	}
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) {
		f.addEdge(enclosing, fn.FullName(), call.Pos())
		return
	}
	iface, _ := sig.Recv().Type().Underlying().(*types.Interface)
	var targets []string
	for _, tn := range f.s.named {
		pointer := types.NewPointer(tn.Type())
		if iface == nil || !types.Implements(pointer, iface) {
			continue
		}
		if method, _, _ := types.LookupFieldOrMethod(pointer, true, tn.Pkg(), fn.Name()); method != nil {
			if impl, ok := method.(*types.Func); ok {
				targets = append(targets, impl.FullName())
			}
		}
	}
	if len(targets) == 1 {
		f.addEdge(enclosing, targets[0], call.Pos())
		return
	}
	f.gap("interface-dispatch", call.Pos(), enclosing, fmt.Sprintf("%s has %d implementation(s) in the module", fn.FullName(), len(targets)))
}

// namedEdge — запасний шлях за іменем там, де типи нічого не сказали.
func (f *fileScan) namedEdge(c callee, call *ast.CallExpr, enclosing string) {
	switch {
	case c.pkg != "":
		if f.s.module[c.pkg] {
			f.addEdge(enclosing, c.pkg+"."+c.name, call.Pos())
		}
	case c.recv == nil:
		if symbol := f.p.ImportPath + "." + c.name; f.s.funcs[symbol] {
			f.addEdge(enclosing, symbol, call.Pos())
		}
	case len(f.s.methods[c.name]) == 1:
		f.addEdge(enclosing, f.s.methods[c.name][0], call.Pos())
	case len(f.s.methods[c.name]) > 1:
		f.gap("ambiguous-method", call.Pos(), enclosing, fmt.Sprintf("%s: %d methods of that name in the module and no type for the receiver", f.text(call.Fun), len(f.s.methods[c.name])))
	}
}

func (f *fileScan) addEdge(from, to string, pos token.Pos) {
	if from == to || f.s.edgeSeen[[2]string{from, to}] {
		return
	}
	f.s.edgeSeen[[2]string{from, to}] = true
	f.s.g.Edges = append(f.s.g.Edges, edge{From: from, To: to, Kind: "syntactic", File: f.rel, Line: f.s.fset.Position(pos).Line})
}
