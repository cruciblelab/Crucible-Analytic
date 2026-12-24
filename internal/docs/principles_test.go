package docs

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryPrincipleNamesTheTestsThatHoldIt keeps PRENSIPLER.md from
// becoming a poster. A principle there says which tests hold it, and a
// renamed or deleted test leaves the sentence standing with nothing under
// it.
//
// Three things: every principle names at least one test, every test it
// names exists, and the first one is the owner's: never trust the client.
func TestEveryPrincipleNamesTheTestsThatHoldIt(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "PRENSIPLER.md"))
	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]bool{}
	declared := regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range declared.FindAllSubmatch(src, -1) {
			tests[string(m[1])] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(tests) < 1000 {
		t.Fatalf("found %d tests; the walk is not reading the tree", len(tests))
	}

	named := regexp.MustCompile("`(Test\\w+)`")
	sections := regexp.MustCompile(`(?m)^## \d+\. `).Split(string(raw), -1)[1:]
	if len(sections) < 10 {
		t.Fatalf("read %d principles; the headings are not \"## 1. ...\" any more", len(sections))
	}
	if !strings.HasPrefix(sections[0], "İstemciye asla güvenme") {
		t.Errorf("the first principle is %q", strings.SplitN(sections[0], "\n", 2)[0])
	}
	for _, section := range sections {
		title := strings.SplitN(section, "\n", 2)[0]
		names := named.FindAllStringSubmatch(section, -1)
		if len(names) == 0 {
			t.Errorf("%q names no test that holds it", title)
		}
		for _, m := range names {
			if !tests[m[1]] {
				t.Errorf("%q is held by %s, and there is no such test", title, m[1])
			}
		}
	}
}
