package invariants

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Text that tells an operator which table of a configuration file to edit.
//
// `devpass` printed "[developer]" under "add this to the configuration
// file", and four other places repeated it. The table is
// [developer_gate]: an operator who pasted what the program printed had a
// panel that started, said nothing, and refused every guarded setting as
// having no password.

// namedTable finds [name], [[name]] and [name.sub] inside a text.
var namedTable = regexp.MustCompile(`\[\[?([a-z][a-z0-9_]*(?:\.[a-z0-9_]+)*)\]\]?`)

// notConfigTables are the bracketed words that are something else.
var notConfigTables = map[string]string{
	"redacted": "what a log line shows in place of a secret",
	"version":  "a placeholder in verify.sh's usage",
	"bicim":    "a table of the panel's message catalogue",
	"dil":      "a table of the panel's message catalogue",
	"metin":    "a table of the panel's message catalogue",
}

// tablesOf adds every table of a configuration struct to out, nested ones
// by their full name.
func tablesOf(t reflect.Type, prefix string, out map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("toml"), ",")
		if name == "" || name == "-" || !(isTable(t.Field(i).Type) || t.Field(i).Type.Kind() == reflect.Map) {
			continue
		}
		out[prefix+name] = true
		tablesOf(t.Field(i).Type, prefix+name+".", out)
	}
}

func TestEveryConfigurationTableNamedInTextExists(t *testing.T) {
	root := repoRoot(t)

	all := map[string]bool{}
	for name, spec := range exampleConfigs {
		own := map[string]bool{}
		tablesOf(reflect.TypeOf(spec.cfg), "", own)
		for table := range own {
			all[table] = true
		}
		// A header in an example has to be a table of that very file's
		// service, whoever else has one by the name.
		for i, line := range strings.Split(readTextFile(t, filepath.Join(root, name)), "\n") {
			if !tableHeader.MatchString(line) {
				continue
			}
			if m := namedTable.FindStringSubmatch(line); m != nil && !own[m[1]] {
				t.Errorf("%s:%d: [%s] is not a table this service reads", name, i+1, m[1])
			}
		}
	}

	used, places := map[string]bool{}, 0
	check := func(where, text string) {
		for _, m := range namedTable.FindAllStringSubmatch(text, -1) {
			places++
			name, _, _ := strings.Cut(m[1], ".")
			switch {
			case all[m[1]]:
			case notConfigTables[name] != "":
				used[name] = true
			default:
				t.Errorf("%s names [%s], and no service has a table by that name", where, m[1])
			}
		}
	}

	docs := []string{"KURULUM.md", "SOZLUK.md", "SECURITY.md"}
	for _, pattern := range []string{"*.example.toml", "docker/*", "release/*.sh", "internal/panel/ui/messages/*.toml"} {
		found, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil || len(found) == 0 {
			t.Fatalf("%s: %d files (%v)", pattern, len(found), err)
		}
		for _, path := range found {
			rel, _ := filepath.Rel(root, path)
			docs = append(docs, filepath.ToSlash(rel))
		}
	}
	for _, name := range docs {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || info.IsDir() {
			continue
		}
		check(name, readTextFile(t, filepath.Join(root, name)))
	}

	// What the programs print, log and show.
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			ast.Inspect(file, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					check(filepath.ToSlash(rel), lit.Value)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	if places < 60 {
		t.Errorf("only %d mentions were read; this test has stopped looking", places)
	}
	for name, why := range notConfigTables {
		if !used[name] {
			t.Errorf("notConfigTables excuses [%s] (%s) and nothing says it any more", name, why)
		}
	}
}

// configPath is a file under the configuration directory, as a command in
// a text would name it.
var configPath = regexp.MustCompile(`/etc/crucible-analytic/([a-z0-9_-]+\.toml)`)

// TestEveryCommandInTheExamplesNamesFilesTheInstallerMakes: the example
// cron line for the known-bot list ran /usr/local/bin/collector with
// config.toml. install.sh makes neither, so whoever copied it had a job
// that failed every Monday and a list that was never fetched.
func TestEveryCommandInTheExamplesNamesFilesTheInstallerMakes(t *testing.T) {
	root := repoRoot(t)
	made := map[string]bool{}
	installer := readTextFile(t, filepath.Join(root, "release", "install.sh"))
	loop := regexp.MustCompile(`(?m)^\s*for file in (collector\.toml [^;]+); do`).FindStringSubmatch(installer)
	if loop == nil {
		t.Fatal("release/install.sh no longer lists the configuration files the way this test reads it")
	}
	for _, f := range strings.Fields(loop[1]) {
		made[f] = true
	}

	texts := []string{"KURULUM.md"}
	for name := range exampleConfigs {
		texts = append(texts, name)
	}
	for _, name := range texts {
		text := readTextFile(t, filepath.Join(root, name))
		for _, m := range configPath.FindAllStringSubmatch(text, -1) {
			// One collector per extra site: the operator makes that file.
			if !made[m[1]] && !strings.HasPrefix(m[1], "collector-") {
				t.Errorf("%s names /etc/crucible-analytic/%s, which install.sh does not make", name, m[1])
			}
		}
		if strings.Contains(text, "/usr/local/bin/") {
			t.Errorf("%s names a program under /usr/local/bin; install.sh puts them in "+
				"/opt/crucible-analytic/bin", name)
		}
	}
}
