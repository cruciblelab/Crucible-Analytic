package invariants

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// An account's sign-in budget is reset in one place: the step that
// establishes the session.
//
// # The defect this exists for
//
// The password, the second-factor code and the recovery code are three
// doors into one account and are counted against one budget. The
// password step used to reset that budget the moment the password was
// right - before the code had been asked for - so somebody holding the
// password could type seven wrong codes, sign in with the password again,
// and type seven more. Measured on 2026-09-28: seventy codes checked in
// 1.6 seconds, against a limit of eight per fifteen minutes. A six-digit
// code falls to that in about two hours, and the second factor was
// decoration for exactly the person it exists to stop.
//
// Nothing failed. Every step was correct on its own; the defect was where
// the reset stood. So the rule is about where: a reset anywhere but
// completeLogin is a reset an attacker can reach by repeating the step
// before it.
//
// # What is checked
//
// Every call to ClearLoginFailures in the tree, by enclosing function. A
// second caller is the failure; so is the one disappearing, because then
// nothing resets the budget and somebody who fumbled once carries it into
// every later visit. (A lift by a site's owner, catalogue #25, forgets
// failures too, and does it inside its own transaction in
// internal/panel - not through this call - with a limit of its own.)
//
// *Bütçeyi sıfırlayan adım, saldırganın tekrarlayabildiği bir adımsa,
// bütçe yoktur.*
func TestOnlyACompletedSignInResetsTheSignInBudget(t *testing.T) {
	const want = "internal/panel/web.completeLogin"

	root := repoRoot(t)
	fset := token.NewFileSet()
	var callers []string
	for _, dir := range sourceRoots {
		err := filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			pkg := filepath.ToSlash(filepath.Dir(rel))
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				// Closures inside a function are that function's calls: a
				// reset handed to a helper still runs where the function
				// runs.
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ClearLoginFailures" {
						callers = append(callers, pkg+"."+fn.Name.Name)
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(callers)

	if len(callers) != 1 || callers[0] != want {
		t.Errorf("ClearLoginFailures is called from %v; want exactly %s.\n"+
			"The budget covers the password, the code and the recovery code together, "+
			"and any step before the session exists can be repeated by whoever is at "+
			"the form - a reset there hands them a fresh budget for the next door.",
			callers, want)
	}
}

// credentialChecks are the calls that say whether a guess was right.
var credentialChecks = map[string]bool{"VerifyPassword": true, "VerifyTOTP": true, "UseRecoveryCode": true}

// uncountedChecks are the functions that ask one without spending a guess,
// and why each may.
var uncountedChecks = map[string]string{
	"confirmTOTP": "checks a code against a secret this session is enrolling and is holding itself; there is nothing to guess",
}

// Every function of the panel that checks a credential spends the guess
// first (panel.BeginLoginAttempt).
//
// The account page asked for the password in three places and counted none
// of them, and the forms that did count asked first and recorded last,
// which any number of simultaneous requests walk through. A new door into
// the account has to answer the same question, so the rule is over the
// tree and not over the doors that exist today.
func TestEveryCredentialCheckSpendsAGuessFirst(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	files, err := filepath.Glob(filepath.Join(root, "internal", "panel", "web", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	checked, exempted := 0, map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var begins, checks token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if sel.Sel.Name == "BeginLoginAttempt" && begins == token.NoPos {
					begins = call.Pos()
				}
				if credentialChecks[sel.Sel.Name] && checks == token.NoPos {
					checks = call.Pos()
				}
				return true
			})
			if checks == token.NoPos {
				continue
			}
			if _, ok := uncountedChecks[fn.Name.Name]; ok {
				exempted[fn.Name.Name] = true
				continue
			}
			checked++
			if begins == token.NoPos || begins > checks {
				t.Errorf("%s: %s checks a credential without spending a guess first; call "+
					"Store.BeginLoginAttempt before it, or say in uncountedChecks why there is nothing to guess",
					fset.Position(checks), fn.Name.Name)
			}
		}
	}
	if checked < 4 {
		t.Errorf("found %d functions that check a credential, want at least the password, code, recovery and "+
			"account forms; this check is not seeing them", checked)
	}
	for name := range uncountedChecks {
		if !exempted[name] {
			t.Errorf("uncountedChecks exempts %s, which checks no credential any more", name)
		}
	}
}

// No page makes an existing account a member of a site by itself.
//
// Holding an account proves nothing about the address on it, so a new
// person reaches a site by accepting an invitation, signed in
// (panel.RegrantMember). Store.AddMember grants on the spot; it is for the
// tests that set a deployment up.
func TestNoPageGrantsAMembershipNobodyAccepted(t *testing.T) {
	root := repoRoot(t)
	seen := 0
	for _, dir := range []string{"cmd", filepath.Join("internal", "panel", "web")} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(src), ".RegrantMember(") {
				seen++
			}
			if strings.Contains(string(src), ".AddMember(") {
				t.Errorf("%s calls Store.AddMember, which puts an account on a site nobody accepted; "+
					"invite them instead", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen == 0 {
		t.Error("nothing calls Store.RegrantMember: this check is not reading the members page")
	}
}

// The developer password is asked in one place in the panel's web layer
// (Server.askGate), so who may spend a guess and which address is
// recorded cannot be decided form by form. Five forms built their own
// request, and each of them left both out (PLAN §X3).
func TestTheDeveloperPasswordIsAskedInOnePlace(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "internal", "panel", "web", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	asked := false
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(src)
		if filepath.Base(path) == "gate.go" {
			asked = strings.Contains(text, "Gate.Verify(") && strings.Contains(text, "panel.GateRequest(")
			continue
		}
		for _, call := range []string{"Gate.Verify(", "devgate.Request{", "GateRequest("} {
			if strings.Contains(text, call) {
				t.Errorf("%s has %s; ask through Server.askGate", filepath.Base(path), call)
			}
		}
	}
	if !asked {
		t.Error("gate.go does not ask the gate through panel.GateRequest")
	}
}
