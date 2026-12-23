package invariants

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// pinnedAction is an action named by commit, with the release it is in a
// comment for the person reading.
var pinnedAction = regexp.MustCompile(`^\s*(?:- )?uses: ([a-z0-9-]+/[a-z0-9/-]+)@([0-9a-f]{40}) # (v[0-9]+\.[0-9]+\.[0-9]+)$`)

// TestEveryActionIsPinnedAndTheTokenOnlyReads.
//
// `uses: actions/checkout@v4` runs whatever that tag points at on the day.
// Whoever can move the tag runs code in this repository's pipeline, with
// its token - and without a permissions block the token's reach is the
// repository's default setting, which may be everything.
func TestEveryActionIsPinnedAndTheTokenOnlyReads(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), ".github", "workflows", "*.y*ml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found (%v)", err)
	}
	commit := map[string]string{} // action -> the commit and tag it is used at
	for _, file := range files {
		name := filepath.Base(file)
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		for i, line := range strings.Split(string(body), "\n") {
			if !regexp.MustCompile(`^\s*(?:- )?uses:`).MatchString(line) {
				continue
			}
			m := pinnedAction.FindStringSubmatch(line)
			if m == nil {
				t.Errorf("%s:%d: not pinned to a commit with its release in a comment:\n  %s",
					name, i+1, strings.TrimSpace(line))
				continue
			}
			at := m[2] + " " + m[3]
			if before := commit[m[1]]; before != "" && before != at {
				t.Errorf("%s:%d: %s is used at %s here and at %s elsewhere", name, i+1, m[1], at, before)
			}
			commit[m[1]] = at
		}

		var wf struct {
			Permissions map[string]string `yaml:"permissions"`
			Jobs        map[string]struct {
				Permissions any `yaml:"permissions"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(body, &wf); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(wf.Permissions) != 1 || wf.Permissions["contents"] != "read" {
			t.Errorf("%s: permissions are %v, want contents: read and nothing else", name, wf.Permissions)
		}
		for id, job := range wf.Jobs {
			if job.Permissions != nil {
				t.Errorf("%s: job %s asks for its own permissions, %v", name, id, job.Permissions)
			}
		}
	}
	if len(commit) == 0 {
		t.Error("no action was read; this test has stopped looking")
	}
}
