package invariants

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The text of every SQL statement is written by this repository, never by
// anybody using it.
//
// # Why the scanner does not already say so
//
// gosec has two rules for exactly this, G201 and G202, and both look for
// calls into database/sql. This project speaks to PostgreSQL through pgx,
// so they have never looked at one of its statements: a green scan said
// nothing about injection at all.
//
// # What is checked
//
// Every argument that a pgx function calls `sql` is followed back to where
// it was written - through variables, helper functions, their parameters
// and every caller that fills them in. Each piece has to be one of:
//
//   - a constant;
//   - a number;
//   - an identifier quoted by pgx (Identifier.Sanitize);
//   - a value of an unexported string type whose every conversion is itself
//     one of these, which is how a closed set of column names is written;
//   - an embedded file.
//
// Anything else is a failure, and there is deliberately no way to argue
// with it but sqlTextElsewhere below. Values belong in $1.
//
// The analysis asks about every assignment a variable ever receives, not
// the one that happens to reach the call, so it can refuse a statement that
// is in fact fine. It has not had to yet, and the cost of that direction is
// a sentence in the list; the cost of the other one is somebody's database.
func TestSQLTextIsWrittenHere(t *testing.T) {
	prog := loadProgram(t)

	seen := map[string]bool{}
	var calls int
	for _, p := range prog.pkgs {
		if p.testSupport {
			continue
		}
		for _, c := range p.calls {
			sql := sqlArgument(c.sig, c.fn)
			if sql < 0 || sql >= len(c.call.Args) {
				continue
			}
			calls++
			for _, bad := range prog.unsafe(p, c.call.Args[sql], map[string]bool{}) {
				where := p.path + "." + c.in
				if why := sqlTextElsewhere[where]; why != "" {
					seen[where] = true
					continue
				}
				t.Errorf("%s: %s sends SQL whose text is not all written in this repository:\n  %s\n"+
					"Pass values as $1. A name that has to vary comes from a closed set of "+
					"constants, or through pgx.Identifier{...}.Sanitize().",
					prog.fset.Position(c.call.Pos()), where, bad)
			}
		}
	}

	// The count is the check that the check is looking. It reads as zero the
	// day the driver renames its parameters.
	if calls < 200 {
		t.Errorf("only %d statements were looked at; the analysis has lost sight of the driver", calls)
	}
	t.Logf("%d statements, every one written here", calls)

	for where, why := range sqlTextElsewhere {
		if !seen[where] {
			t.Errorf("%s is excused (%s) and no longer needs to be; delete the line", where, why)
		}
	}
}

// sqlTextElsewhere is where a statement's text comes from outside the
// source, and what makes that acceptable.
var sqlTextElsewhere = map[string]string{}

// --- loading ---

type sqlCall struct {
	call *ast.CallExpr
	fn   string // the callee's full name, or "" for a call through a variable
	sig  *types.Signature
	in   string // the enclosing function
}

type sqlPkg struct {
	path        string
	info        *types.Info
	files       []*ast.File
	calls       []sqlCall
	testSupport bool
}

type located struct {
	p *sqlPkg
	e ast.Expr
}

type paramOf struct {
	fn       string
	index    int
	variadic bool
}

type sqlProgram struct {
	fset *token.FileSet
	pkgs []*sqlPkg

	writes      map[string][]located // everything a variable or field is ever given
	returns     map[string][][]located
	callers     map[string][]located // *ast.CallExpr by callee
	usedAsValue map[string]token.Pos
	conversions map[string][]located
	params      map[string]paramOf
	embedded    map[string]bool
	opaque      map[string]token.Pos // written through something this analysis cannot see
}

func loadProgram(t *testing.T) *sqlProgram {
	t.Helper()
	root := repoRoot(t)
	cmd := exec.Command("go", "list", "-export", "-deps",
		"-json=ImportPath,Dir,GoFiles,Export,Module", "./cmd/...", "./internal/...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}

	type listed struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
		Module                  *struct{ Main bool }
	}
	exports := map[string]string{}
	var mine []listed
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var l listed
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[l.ImportPath] = l.Export
		if l.Module != nil && l.Module.Main {
			mine = append(mine, l)
		}
	}
	if len(mine) < 40 {
		t.Fatalf("go list found %d packages of this module", len(mine))
	}

	prog := &sqlProgram{
		fset: token.NewFileSet(), writes: map[string][]located{}, returns: map[string][][]located{},
		callers: map[string][]located{}, usedAsValue: map[string]token.Pos{},
		conversions: map[string][]located{}, params: map[string]paramOf{},
		embedded: map[string]bool{}, opaque: map[string]token.Pos{},
	}
	imp := importer.ForCompiler(prog.fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
	for _, l := range mine {
		p := &sqlPkg{
			path: strings.TrimPrefix(l.ImportPath, modulePrefix),
			info: &types.Info{
				Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
				Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
			},
		}
		// Helpers for the suites, compiled into no program.
		p.testSupport = p.path == "internal/testdb" || p.path == "internal/browsertest"
		for _, name := range l.GoFiles {
			f, err := parser.ParseFile(prog.fset, filepath.Join(l.Dir, name), nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			p.files = append(p.files, f)
		}
		conf := types.Config{Importer: imp}
		if _, err := conf.Check(l.ImportPath, prog.fset, p.files, p.info); err != nil {
			t.Fatalf("type-checking %s: %v", l.ImportPath, err)
		}
		prog.pkgs = append(prog.pkgs, p)
	}
	for _, p := range prog.pkgs {
		for _, f := range p.files {
			prog.index(p, f)
		}
	}
	return prog
}

const modulePrefix = "github.com/cruciblelab/crucible-analytic/"

// key names an object the same way whichever package is looking at it: a
// package seen from outside is a different set of objects from the same one
// seen from its own source.
func (prog *sqlProgram) key(obj types.Object) string {
	switch o := obj.(type) {
	case *types.Func:
		return o.Origin().FullName()
	case *types.Var:
		if o.IsField() || (o.Pkg() != nil && o.Parent() == o.Pkg().Scope()) {
			pos := prog.fset.Position(o.Pos())
			// Field names repeat across structs; the line they are declared
			// on does not. Export data keeps the line.
			return fmt.Sprintf("%s.%s:%s:%d", o.Pkg().Path(), o.Name(), filepath.Base(pos.Filename), pos.Line)
		}
	}
	return fmt.Sprintf("%s@%d", obj.Name(), obj.Pos())
}

func (prog *sqlProgram) index(p *sqlPkg, f *ast.File) {
	give := func(target ast.Expr, value ast.Expr) {
		if k := prog.target(p, target); k != "" {
			prog.writes[k] = append(prog.writes[k], located{p, value})
		}
	}
	hide := func(target ast.Expr) {
		if k := prog.target(p, target); k != "" {
			prog.opaque[k] = target.Pos()
		}
	}
	callee := map[ast.Node]bool{}

	var enclosing string
	var fnStack []string
	var visit func(n ast.Node) bool
	bindParams := func(key string, sig *types.Signature) {
		for i := 0; i < sig.Params().Len(); i++ {
			prog.params[prog.key(sig.Params().At(i))] = paramOf{key, i, sig.Variadic() && i == sig.Params().Len()-1}
		}
	}
	collectReturn := func(key string, results []ast.Expr) {
		row := make([]located, len(results))
		for i, r := range results {
			row[i] = located{p, r}
		}
		prog.returns[key] = append(prog.returns[key], row)
	}
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			key := fmt.Sprintf("literal@%d", n.Pos())
			if sig, ok := p.info.Types[n].Type.(*types.Signature); ok {
				bindParams(key, sig)
			}
			fnStack = append(fnStack, key)
			ast.Inspect(n.Body, visit)
			fnStack = fnStack[:len(fnStack)-1]
			return false
		case *ast.ReturnStmt:
			if len(fnStack) > 0 {
				collectReturn(fnStack[len(fnStack)-1], n.Results)
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i := range n.Lhs {
					give(n.Lhs[i], n.Rhs[i])
				}
			} else {
				for i := range n.Lhs {
					give(n.Lhs[i], &ast.IndexExpr{X: n.Rhs[0], Index: &ast.BasicLit{Kind: token.INT, Value: fmt.Sprint(i), ValuePos: token.NoPos}})
				}
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				switch {
				case len(n.Values) == len(n.Names):
					give(name, n.Values[i])
				case len(n.Values) == 1:
					hide(name)
				}
			}
		case *ast.RangeStmt:
			// The element of a collection is as safe as the collection.
			if n.Key != nil {
				give(n.Key, n.X)
			}
			if n.Value != nil {
				give(n.Value, n.X)
			}
		case *ast.UnaryExpr:
			// Whoever holds the address can write through it: a Scan, a
			// decoder, a flag.
			if n.Op == token.AND {
				if _, lit := n.X.(*ast.CompositeLit); !lit {
					hide(n.X)
				}
			}
		case *ast.CompositeLit:
			st, ok := p.info.Types[n].Type.Underlying().(*types.Struct)
			if !ok {
				break
			}
			for i, el := range n.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					give(kv.Key, kv.Value)
				} else {
					k := prog.key(st.Field(i))
					prog.writes[k] = append(prog.writes[k], located{p, el})
				}
			}
		case *ast.CallExpr:
			prog.call(p, n, enclosing, callee)
		case *ast.Ident:
			if fn, ok := p.info.Uses[n].(*types.Func); ok && !callee[n] {
				prog.usedAsValue[prog.key(fn)] = n.Pos()
			}
		}
		return true
	}

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			fn, ok := p.info.Defs[d.Name].(*types.Func)
			if !ok || d.Body == nil {
				continue
			}
			enclosing = d.Name.Name
			if recv := fn.Signature().Recv(); recv != nil {
				enclosing = types.TypeString(recv.Type(), func(*types.Package) string { return "" }) + "." + enclosing
				enclosing = strings.TrimPrefix(enclosing, "*")
			}
			key := prog.key(fn)
			bindParams(key, fn.Signature())
			fnStack = []string{key}
			ast.Inspect(d.Body, visit)
		case *ast.GenDecl:
			enclosing, fnStack = "package scope", nil
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, doc := range []*ast.CommentGroup{d.Doc, vs.Doc} {
					if doc == nil {
						continue
					}
					for _, c := range doc.List {
						if strings.HasPrefix(c.Text, "//go:embed ") {
							prog.embedded[prog.key(p.info.Defs[vs.Names[0]])] = true
						}
					}
				}
			}
			ast.Inspect(d, visit)
		}
	}
}

// call files one call: who is called, and whether it converts a value into
// a named string type.
func (prog *sqlProgram) call(p *sqlPkg, n *ast.CallExpr, enclosing string, callee map[ast.Node]bool) {
	fun := ast.Unparen(n.Fun)
	if tv := p.info.Types[fun]; tv.IsType() {
		if named, ok := tv.Type.(*types.Named); ok && isString(named) && len(n.Args) == 1 {
			k := named.Obj().Pkg().Path() + "." + named.Obj().Name()
			prog.conversions[k] = append(prog.conversions[k], located{p, n.Args[0]})
		}
		return
	}
	sig, ok := p.info.Types[fun].Type.(*types.Signature)
	if !ok {
		return // a builtin
	}
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	case *ast.IndexExpr: // a generic function, instantiated
		id, _ = f.X.(*ast.Ident)
	}
	name := ""
	if id != nil {
		callee[id] = true
		if fn, ok := p.info.Uses[id].(*types.Func); ok {
			name = prog.key(fn)
		} else if v, ok := p.info.Uses[id].(*types.Var); ok {
			prog.callers["var "+prog.key(v)] = append(prog.callers["var "+prog.key(v)], located{p, n})
		}
	}
	if name != "" {
		prog.callers[name] = append(prog.callers[name], located{p, n})
	}
	// A builder is a variable written by its methods.
	if sel, ok := fun.(*ast.SelectorExpr); ok && strings.HasPrefix(name, "(*strings.Builder).Write") {
		if k := prog.target(p, sel.X); k != "" {
			prog.writes[k] = append(prog.writes[k], located{p, n.Args[0]})
		}
	}
	p.calls = append(p.calls, sqlCall{call: n, fn: name, sig: sig, in: enclosing})
}

// target is the key of the variable or field an expression stores into, or
// "" for the blank identifier. Storing into an element stores into the
// collection.
func (prog *sqlProgram) target(p *sqlPkg, e ast.Expr) string {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		if obj := p.info.ObjectOf(e); obj != nil && e.Name != "_" {
			return prog.key(obj)
		}
	case *ast.SelectorExpr:
		if obj := p.info.ObjectOf(e.Sel); obj != nil {
			return prog.key(obj)
		}
	case *ast.IndexExpr:
		return prog.target(p, e.X)
	case *ast.StarExpr:
		return prog.target(p, e.X)
	}
	return ""
}

// sqlArgument is the position of the parameter that carries the statement,
// or -1. The driver names it, in every function it has.
func sqlArgument(sig *types.Signature, fn string) int {
	driver := strings.Contains(fn, "github.com/jackc/pgx/") || strings.Contains(fn, "database/sql.")
	for i := 0; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		if b, ok := p.Type().(*types.Basic); !ok || b.Kind() != types.String {
			continue
		}
		if p.Name() == "sql" || (driver && p.Name() == "query") {
			return i
		}
	}
	return -1
}

// --- following a value back ---

// sanitizer matches the one function whose output is safe whatever went in.
var sanitizer = regexp.MustCompile(`^\(github\.com/jackc/pgx/v5\.Identifier\)\.Sanitize$`)

// passThrough are functions whose result is made only of their arguments.
var passThrough = map[string]bool{
	"strings.Join": true, "strings.TrimSpace": true, "strings.TrimSuffix": true, "strings.TrimPrefix": true,
	"strings.Repeat": true, "strings.ReplaceAll": true, "strings.ToLower": true, "strings.ToUpper": true,
	"strings.Split": true, "strings.Trim": true, "fmt.Sprintf": true, "fmt.Sprint": true,
}

// unsafe returns why an expression may carry text from outside, or nothing.
//
// open holds what is already being asked about: a variable built from
// itself (`sql += ...`) is as safe as the rest of what goes into it.
func (prog *sqlProgram) unsafe(p *sqlPkg, e ast.Expr, open map[string]bool) []string {
	at := func(format string, args ...any) []string {
		pos := prog.fset.Position(e.Pos())
		return []string{fmt.Sprintf("%s:%d: ", filepath.Base(pos.Filename), pos.Line) + fmt.Sprintf(format, args...)}
	}
	all := func(where []located) []string {
		var bad []string
		for _, l := range where {
			bad = append(bad, prog.unsafe(l.p, l.e, open)...)
		}
		return bad
	}

	tv, typed := p.info.Types[e]
	if typed {
		if tv.Value != nil || tv.IsNil() {
			return nil
		}
		if named, ok := tv.Type.(*types.Named); ok && !named.Obj().Exported() && isString(named) {
			k := named.Obj().Pkg().Path() + "." + named.Obj().Name()
			if open["type "+k] {
				return nil
			}
			open["type "+k] = true
			return all(prog.conversions[k])
		}
		if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Info()&(types.IsNumeric|types.IsBoolean) != 0 {
			return nil
		}
	}

	switch e := e.(type) {
	case *ast.ParenExpr:
		return prog.unsafe(p, e.X, open)
	case *ast.BinaryExpr:
		return append(prog.unsafe(p, e.X, open), prog.unsafe(p, e.Y, open)...)
	case *ast.SliceExpr:
		return prog.unsafe(p, e.X, open)
	case *ast.StarExpr:
		return prog.unsafe(p, e.X, open)
	case *ast.UnaryExpr:
		return prog.unsafe(p, e.X, open)
	case *ast.IndexExpr:
		if call, ok := e.X.(*ast.CallExpr); ok {
			if lit, ok := e.Index.(*ast.BasicLit); ok && lit.Pos() == token.NoPos {
				var i int
				fmt.Sscan(lit.Value, &i)
				return prog.result(p, call, i, open)
			}
		}
		return prog.unsafe(p, e.X, open)
	case *ast.CompositeLit:
		var bad []string
		for _, el := range e.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			bad = append(bad, prog.unsafe(p, el, open)...)
		}
		return bad
	case *ast.CallExpr:
		return prog.result(p, e, 0, open)
	case *ast.Ident:
		return prog.variable(p, p.info.ObjectOf(e), open, at)
	case *ast.SelectorExpr:
		return prog.variable(p, p.info.ObjectOf(e.Sel), open, at)
	}
	return at("%T is not something this analysis can follow", e)
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// result is unsafe for what a call returns in position i.
func (prog *sqlProgram) result(p *sqlPkg, call *ast.CallExpr, i int, open map[string]bool) []string {
	fun := ast.Unparen(call.Fun)
	args := func() []string {
		var bad []string
		for _, a := range call.Args {
			bad = append(bad, prog.unsafe(p, a, open)...)
		}
		return bad
	}
	if p.info.Types[fun].IsType() {
		return args() // string(x)
	}
	if id, ok := fun.(*ast.Ident); ok {
		if _, builtin := p.info.Uses[id].(*types.Builtin); builtin {
			if id.Name == "make" || id.Name == "new" {
				return nil // empty
			}
			return args() // append
		}
	}
	var fn *types.Func
	switch f := fun.(type) {
	case *ast.Ident:
		fn, _ = p.info.Uses[f].(*types.Func)
	case *ast.SelectorExpr:
		fn, _ = p.info.Uses[f.Sel].(*types.Func)
	}
	pos := prog.fset.Position(call.Pos())
	where := fmt.Sprintf("%s:%d: ", filepath.Base(pos.Filename), pos.Line)
	if fn == nil {
		return []string{where + "the result of a function held in a variable"}
	}
	name := prog.key(fn)
	switch {
	case sanitizer.MatchString(name), name == "strconv.Itoa":
		return nil
	case passThrough[name]:
		return args()
	case name == "(*strings.Builder).String":
		return prog.unsafe(p, fun.(*ast.SelectorExpr).X, open)
	}
	if open["result "+name] {
		return nil
	}
	rows, mine := prog.returns[name]
	if !mine {
		return []string{where + "the result of " + name}
	}
	open["result "+name] = true
	var bad []string
	for _, row := range rows {
		if i < len(row) {
			bad = append(bad, prog.unsafe(row[i].p, row[i].e, open)...)
		} else if len(row) == 1 {
			if inner, ok := row[0].e.(*ast.CallExpr); ok { // return f()
				bad = append(bad, prog.result(row[0].p, inner, i, open)...)
			}
		} else {
			bad = append(bad, where+name+" returns through named results")
		}
	}
	return bad
}

// variable is unsafe for everything a variable, field or parameter is given.
func (prog *sqlProgram) variable(p *sqlPkg, obj types.Object, open map[string]bool,
	at func(string, ...any) []string) []string {

	v, ok := obj.(*types.Var)
	if !ok {
		return at("%v is not a variable", obj)
	}
	k := prog.key(v)
	if open[k] || prog.embedded[k] {
		return nil
	}
	open[k] = true

	var bad []string
	if pos, hidden := prog.opaque[k]; hidden && !isBuilder(v.Type()) {
		bad = append(bad, fmt.Sprintf("%s is filled in through its address at %s", v.Name(), prog.fset.Position(pos)))
	}
	for _, w := range prog.writes[k] {
		bad = append(bad, prog.unsafe(w.p, w.e, open)...)
	}
	par, isParam := prog.params[k]
	if !isParam {
		if len(prog.writes[k]) == 0 && len(bad) == 0 && !isBuilder(v.Type()) {
			// Never given anything: the zero value, or something this
			// analysis did not see. Only the second is possible for a
			// value that is then used.
			return at("%s is never given a value this analysis can see", v.Name())
		}
		return bad
	}

	// A parameter carries whatever its callers pass.
	calls, pos, used := prog.callersOf(par.fn)
	if sqlArgumentName(v) && !used && !strings.HasPrefix(par.fn, "literal@") {
		return bad // the callers are asked themselves, by the parameter's name
	}
	if used {
		return append(bad, fmt.Sprintf("%s is a parameter of %s, which is passed around as a value at %s",
			v.Name(), par.fn, prog.fset.Position(pos)))
	}
	if strings.HasPrefix(par.fn, "literal@") {
		return append(bad, at("%s is a parameter of a function literal", v.Name())...)
	}
	if len(calls) == 0 {
		return append(bad, at("%s is a parameter of %s, and nothing seen here calls that", v.Name(), par.fn)...)
	}
	for _, c := range calls {
		args := c.e.(*ast.CallExpr).Args
		if par.index >= len(args) {
			continue
		}
		pass := args[par.index : par.index+1]
		if par.variadic {
			pass = args[par.index:]
		}
		for _, a := range pass {
			bad = append(bad, prog.unsafe(c.p, a, open)...)
		}
	}
	return bad
}

// callersOf is every call that can reach a function, and where it is passed
// around as a value, if it is: then its callers cannot be listed.
//
// A method is also reached through any interface that has one of its name.
func (prog *sqlProgram) callersOf(fn string) (calls []located, pos token.Pos, asValue bool) {
	names := []string{fn}
	if i := strings.LastIndex(fn, "."); strings.HasPrefix(fn, "(") && i > 0 {
		for _, seen := range []map[string]bool{keys(prog.callers), keys(prog.usedAsValue)} {
			for other := range seen {
				if other != fn && strings.HasPrefix(other, "("+modulePrefix) && strings.HasSuffix(other, fn[i:]) {
					names = append(names, other)
				}
			}
		}
	}
	sort.Strings(names)
	for _, n := range slices.Compact(names) {
		calls = append(calls, prog.callers[n]...)
		if p, used := prog.usedAsValue[n]; used {
			pos, asValue = p, true
		}
	}
	return calls, pos, asValue
}

func keys[V any](m map[string]V) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func sqlArgumentName(v *types.Var) bool { return v.Name() == "sql" && isString(v.Type()) }

func isBuilder(t types.Type) bool {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	return t.String() == "strings.Builder"
}
