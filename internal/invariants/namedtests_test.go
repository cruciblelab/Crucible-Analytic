package invariants

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// A comment that says "TestX holds this" is where a reader stops looking.
// A dozen of them named a test that was not there: most had been renamed, and
// one - that a failing sweep does not stop the others - had never been
// written, so the rule it vouched for was nobody's.

// TestEveryTestACommentNamesExists asks it of every Go file.
//
// A name counts as found when some test begins with it, because a comment
// also names a group ("-run TestLive") and breaks a long name over two
// lines.
func TestEveryTestACommentNamesExists(t *testing.T) {
	root := filepath.Join("..", "..")
	name := regexp.MustCompile(`\bTest[A-Z]\w+`)

	type mention struct{ where, test string }
	var mentions []mention
	var tests []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); path != root && (strings.HasPrefix(n, ".") || n == "testdata" || n == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		// A comment on a field called TestTo names the field.
		here := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				here[id.Name] = true
			}
			return true
		})
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasSuffix(path, "_test.go") &&
				strings.HasPrefix(fn.Name.Name, "Test") {
				tests = append(tests, fn.Name.Name)
			}
		}
		for _, group := range f.Comments {
			for _, c := range group.List {
				for _, test := range name.FindAllString(c.Text, -1) {
					if !here[test] {
						mentions = append(mentions, mention{fset.Position(c.Pos()).String(), test})
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(tests)
	if len(tests) < 1000 || len(mentions) < 50 {
		t.Fatalf("found %d tests and %d comments naming one; the walk is not reading the tree",
			len(tests), len(mentions))
	}
	for _, m := range mentions {
		at := sort.SearchStrings(tests, m.test)
		if at == len(tests) || !strings.HasPrefix(tests[at], m.test) {
			t.Errorf("%s names %s, and there is no such test", m.where, m.test)
		}
	}
}
