// What a package has to be before anybody runs a file out of it.
//
// No build tag, unlike the other tests of release/: nothing here needs a
// real package, only something shaped like one, so it can run in the gate
// instead of once a night.
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/cruciblelab/crucible-analytic/internal/releasesign"
	"github.com/cruciblelab/crucible-analytic/internal/relupdate"
)

const stagedVersion = "v0.25.0"

// stagedPackage writes a small package with the real verify.sh in it and a
// real releasesign beside it, lists it and signs the list.
//
// The tool is compiled rather than stood in for: what the script does with
// its exit status is half of what is being tested.
func stagedPackage(t *testing.T, change func(files map[string]string)) (root, pub string) {
	t.Helper()
	key, err := releasesign.Generate()
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(t.TempDir(), "crucible-analytic-"+stagedVersion)
	script, err := os.ReadFile("verify.sh")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"VERSION":           "version: " + stagedVersion + "\n",
		"KURULUM.md":        "kurulum\n",
		"bin/collector":     "#!/bin/sh\necho collector\n",
		"release/verify.sh": string(script),
	}
	if change != nil {
		change(files)
	}
	for name, body := range files {
		writeUnder(t, root, name, body)
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(root, "bin", "releasesign"),
		"../cmd/releasesign").CombinedOutput(); err != nil {
		t.Fatalf("building releasesign: %v\n%s", err, out)
	}

	var sums strings.Builder
	for _, name := range filesUnder(t, root) {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(body)
		fmt.Fprintf(&sums, "%s  ./%s\n", hex.EncodeToString(h[:]), name)
	}
	sig, err := key.Sign([]byte(sums.String()))
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, root, "SHA256SUMS", sums.String())
	writeUnder(t, root, "SHA256SUMS.sig", string(sig))
	return root, key.Public().String()
}

func writeUnder(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasPrefix(name, "bin/") || strings.HasSuffix(name, ".sh") {
		mode = 0o755
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func filesUnder(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		out = append(out, rel)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// verifyPackage runs the package's own verify.sh the way somebody who
// unpacked it does: from inside it, with no source tree anywhere near.
func verifyPackage(root, pub string, args ...string) (string, error) {
	cmd := exec.Command("./release/verify.sh", append([]string{"."}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CA_RELEASE_PUBKEY="+pub)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// updaterVerdict is what the panel's update button would say about the
// same tree, asked of the code it runs.
func updaterVerdict(t *testing.T, root, pub string) error {
	t.Helper()
	key, err := releasesign.ParsePublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	if err := tw.AddFS(os.DirFS(filepath.Dir(root))); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive.Bytes())
	}))
	defer srv.Close()
	src := relupdate.Source{BaseURL: srv.URL, Client: srv.Client(), PublicKey: key}
	_, err = src.Fetch(context.Background(), stagedVersion, t.TempDir())
	return err
}

// TestTheHandCheckAndTheUpdaterRefuseTheSamePackages.
//
// Two implementations of one rule, in two languages, asked about the same
// trees. The script used to accept a package holding a file its signed
// list did not name - and install.sh copies whatever is in bin/ - so a
// package could pass by hand and carry a binary nobody signed.
func TestTheHandCheckAndTheUpdaterRefuseTheSamePackages(t *testing.T) {
	cases := []struct {
		what   string
		files  func(map[string]string)
		after  func(t *testing.T, root string)
		wantIn string // what verify.sh has to name; empty means accepted
	}{
		{what: "a package nobody touched"},
		{
			what: "a binary the list does not name",
			after: func(t *testing.T, root string) {
				writeUnder(t, root, "bin/helper", "#!/bin/sh\necho v0.25.0\n")
			},
			wantIn: "bin/helper",
		},
		{
			what: "a hidden file the list does not name",
			after: func(t *testing.T, root string) {
				writeUnder(t, root, "release/.profile", "x\n")
			},
			wantIn: "release/.profile",
		},
		{
			what: "a link",
			after: func(t *testing.T, root string) {
				if err := os.Symlink("/etc/shadow", filepath.Join(root, "bin", "sneaky")); err != nil {
					t.Fatal(err)
				}
			},
			wantIn: "bin/sneaky",
		},
		{
			what: "a listed file that is not the one that was signed",
			after: func(t *testing.T, root string) {
				writeUnder(t, root, "bin/collector", "#!/bin/sh\necho baska\n")
			},
			wantIn: "do not match",
		},
		{
			what: "a listed file that is missing",
			after: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "bin", "collector")); err != nil {
					t.Fatal(err)
				}
			},
			wantIn: "do not match",
		},
		{
			what:   "another release of ours under this one's name",
			files:  func(f map[string]string) { f["VERSION"] = "version: v0.9.0+L3\n" },
			wantIn: "v0.9.0+L3",
		},
		{
			what:   "a package from before the version was signed",
			files:  func(f map[string]string) { delete(f, "VERSION") },
			wantIn: "v0.24.0+L4",
		},
		{
			what: "no signature",
			after: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "SHA256SUMS.sig")); err != nil {
					t.Fatal(err)
				}
			},
			wantIn: "unsigned",
		},
		{
			what: "a list edited after it was signed",
			after: func(t *testing.T, root string) {
				f, err := os.OpenFile(filepath.Join(root, "SHA256SUMS"), os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if _, err := f.WriteString("\n"); err != nil {
					t.Fatal(err)
				}
			},
			wantIn: "signature does not match",
		},
	}

	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			root, pub := stagedPackage(t, c.files)
			if c.after != nil {
				c.after(t, root)
			}
			out, byHand := verifyPackage(root, pub)
			byButton := error(nil)
			if c.what != "a link" {
				// tar.AddFS will not archive one, and fetch_test.go refuses a
				// link at the archive, before there is a tree to look at.
				byButton = updaterVerdict(t, root, pub)
			}

			if c.wantIn == "" {
				if byHand != nil || byButton != nil {
					t.Fatalf("refused: by hand %v, by the updater %v\n%s", byHand, byButton, out)
				}
				if !strings.Contains(out, "signed and verified") || !strings.Contains(out, stagedVersion) {
					t.Errorf("the verdict does not name the version and say the signature was "+
						"checked:\n%s", out)
				}
				return
			}
			if byHand == nil {
				t.Errorf("verify.sh accepted it:\n%s", out)
			} else if !strings.Contains(out, c.wantIn) {
				t.Errorf("verify.sh refused without saying %q:\n%s", c.wantIn, out)
			}
			if byButton == nil && c.what != "a link" {
				t.Error("the updater accepted it")
			}
		})
	}
}

// TestTheCommandsTheGuideGivesProveOrigin runs the block in KURULUM.md
// section 3 exactly as it is printed, in an unpacked package.
//
// It is the only check in this project that does not rest on something
// out of the package, so it is the one that has to be right: the prefix
// that turns 32 bytes into a key openssl reads, and the separator
// internal/releasesign puts in front of the list, are both written out in
// a document and nowhere the compiler looks.
func TestTheCommandsTheGuideGivesProveOrigin(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("no openssl on this machine")
	}
	guide, err := os.ReadFile("../KURULUM.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(guide), "\n### Paketi doğrulamak\n")
	if !ok {
		t.Fatal("KURULUM.md has no section called Paketi doğrulamak")
	}
	_, rest, _ = strings.Cut(rest, "```bash\n")
	block, _, ok := strings.Cut(rest, "```")
	if !ok || !strings.Contains(block, "openssl") {
		t.Fatalf("the section's first block is not the openssl one:\n%s", block)
	}
	const placeholder = "ANAHTAR=..."
	if strings.Count(block, placeholder) != 1 {
		t.Fatalf("the block does not ask for the key once, as %q:\n%s", placeholder, block)
	}
	follow := func(root, pub string) string {
		cmd := exec.Command("bash", "-c", strings.Replace(block, placeholder, "ANAHTAR="+pub, 1))
		cmd.Dir = root
		out, _ := cmd.CombinedOutput()
		return string(out)
	}

	root, pub := stagedPackage(t, nil)
	out := follow(root, pub)
	for _, want := range []string{"Signature Verified Successfully", "signed and verified", stagedVersion} {
		if !strings.Contains(out, want) {
			t.Errorf("following the guide on a good package did not print %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "DURUN") {
		t.Errorf("following the guide on a good package told the reader to stop:\n%s", out)
	}

	// Somebody else's package: whole, signed, and by another key. Its own
	// scripts could say anything, so the refusal has to come from the
	// first command.
	other, _ := stagedPackage(t, nil)
	writeUnder(t, other, "release/verify.sh", "#!/bin/sh\necho 'signed and verified'\n")
	if out := follow(other, pub); !strings.Contains(out, "DURUN: bu paket bizim değil") {
		t.Errorf("following the guide on a package signed by somebody else did not say to stop:\n%s", out)
	}
}
