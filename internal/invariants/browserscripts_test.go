package invariants

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Where playwright lives is a fact about one machine. A browser script
// names the development container's path and internal/browsertest replaces
// it; a script written straight to disk passes there and cannot start
// anywhere else, which is how CI 469 went red on a page that was fine.
func TestEveryBrowserScriptAsksWherePlaywrightIs(t *testing.T) {
	root := filepath.Join("..", "..")
	// In two parts, so this file does not count itself.
	const module, prepare = "/lib/node_modules/" + "playwright/index.js", "browsertest." + "Prepare("

	scripts := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); path != root && (strings.HasPrefix(n, ".") || n == "browsertest" || n == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		imports, prepared := strings.Count(string(body), module), strings.Count(string(body), prepare)
		scripts += imports
		if imports != prepared {
			t.Errorf("%s holds %d browser script(s) and passes %d through browsertest.Prepare; "+
				"one that is not runs only on the machine it was written on", path, imports, prepared)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scripts < 10 {
		t.Fatalf("found %d browser scripts, so this is no longer reading where they are", scripts)
	}
}
