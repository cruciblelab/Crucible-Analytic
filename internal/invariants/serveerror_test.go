package invariants

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// A server that could not serve ends its process, at once and saying why.
//
// Every main runs its server in the foreground and its other work on
// goroutines that end with ctx, then waits for them. The wait was written
// for a shutdown, where ctx has ended. When ListenAndServe returned an
// error instead - a taken port, a missing certificate - nothing had ended
// it: the collector, and the beacon with asn_lookup on, sat there serving
// nobody and writing a healthy heartbeat, their supervisor saw a running
// process, and the reason was logged when somebody killed it.
//
// So: in a main that calls ListenAndServe, before anything is waited for,
// an `if err != nil` on its result logs the error and ends the process or
// the context everything runs under.
func TestAServerThatCannotServeEndsItsProcess(t *testing.T) {
	root := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	serving := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		for _, f := range goFilesIn(t, filepath.Join(root, "cmd", entry.Name())) {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != "main" || fn.Recv != nil || fn.Body == nil {
					continue
				}
				at, result := serveStatement(fn.Body)
				if at < 0 {
					continue
				}
				serving++
				cancels := causeCancels(fn.Body, localName(f, "context"))
				said, ended := false, false
				for _, stmt := range fn.Body.List[at+1:] {
					if (!said || !ended) && waits(stmt) {
						t.Errorf("cmd/%s waits for something after ListenAndServe before a failure of it "+
							"has been logged (%v) and has ended the process or its context (%v).\n"+
							"What is waited for ends with ctx, and nothing ends ctx when a server fails",
							entry.Name(), said, ended)
						break
					}
					if s, e := handlesFailure(stmt, result, cancels); s || e {
						said, ended = said || s, ended || e
					}
				}
				if !said || !ended {
					t.Errorf("cmd/%s: a ListenAndServe that fails is logged: %v, ends the process: %v",
						entry.Name(), said, ended)
				}
			}
		}
	}
	if serving < 4 {
		t.Errorf("found %d mains calling ListenAndServe, want at least 4", serving)
	}
}

// serveStatement finds `x := server.ListenAndServe(ctx)` at the top level
// of main and returns where it is and x.
func serveStatement(body *ast.BlockStmt) (int, string) {
	for i, stmt := range body.List {
		as, ok := stmt.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		call, ok := as.Rhs[0].(*ast.CallExpr)
		if !ok {
			continue
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if id, isIdent := as.Lhs[0].(*ast.Ident); ok && isIdent && sel.Sel.Name == "ListenAndServe" {
			return i, id.Name
		}
	}
	return -1, ""
}

// causeCancels names the cancel functions body gets from
// context.WithCancelCause.
func causeCancels(body *ast.BlockStmt, ctxPkg string) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != 2 || len(as.Rhs) != 1 {
			return true
		}
		call, ok := as.Rhs[0].(*ast.CallExpr)
		if ok && isSelector(call.Fun, ctxPkg, "WithCancelCause") {
			if id, ok := as.Lhs[1].(*ast.Ident); ok {
				out[id.Name] = true
			}
		}
		return true
	})
	return out
}

// waits reports whether stmt receives from a channel.
func waits(stmt ast.Stmt) bool {
	found := false
	ast.Inspect(stmt, func(n ast.Node) bool {
		if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
			found = true
		}
		return !found
	})
	return found
}

// handlesFailure reports whether stmt is `if <result> != nil { ... }` and
// what its body does: log at Error, and end the context or the process.
// fatal, the panel's, does both.
func handlesFailure(stmt ast.Stmt, result string, cancels map[string]bool) (said, ended bool) {
	branch, ok := stmt.(*ast.IfStmt)
	if !ok {
		return false, false
	}
	cond, ok := branch.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return false, false
	}
	if id, ok := cond.X.(*ast.Ident); !ok || id.Name != result {
		return false, false
	}
	ast.Inspect(branch.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.Ident:
			said = said || f.Name == "fatal"
			ended = ended || f.Name == "fatal" || cancels[f.Name]
		case *ast.SelectorExpr:
			said = said || f.Sel.Name == "Error"
			ended = ended || isSelector(f, "os", "Exit")
		}
		return true
	})
	return said, ended
}
