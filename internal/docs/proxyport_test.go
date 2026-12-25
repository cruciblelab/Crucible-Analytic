package docs

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestTheProxyExamplesKeepThePanelsPort.
//
// The panel builds the owner's invitation link from the Host header. The
// guide's nginx example passed $host, which has no port in it: with the
// panel on 8443 the link pointed at 443, and on a server with one address
// that is the customer's site. The one-time token went there.
func TestTheProxyExamplesKeepThePanelsPort(t *testing.T) {
	header := regexp.MustCompile(`(?m)^\s*proxy_set_header\s+Host\s+(\S+);`)
	found := 0
	for _, name := range []string{"KURULUM.md", "README.md"} {
		body, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range header.FindAllStringSubmatch(string(body), -1) {
			found++
			if m[1] != "$http_host" {
				t.Errorf("%s: an nginx example passes Host as %s, which drops a port other than 443", name, m[1])
			}
		}
	}
	if found < 2 {
		t.Errorf("found %d nginx examples that pass Host; KURULUM.md has at least two", found)
	}
}
