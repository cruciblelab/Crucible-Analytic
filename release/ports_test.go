// No two shipped defaults claim the same port.
//
// Found by running the whole product from its own tarball: the
// collector's backend_addr - the customer's website - and the read
// API's listen_addr both defaulted to 127.0.0.1:8080. Every service
// started, nothing logged a fault, and an operator who edited neither
// had pointed their traffic proxy at the analytics API. The site would
// have answered every visitor with JSON.
//
// It is the worst kind of misconfiguration: two files, each correct on
// its own, wrong only when read together - which is never, because
// nobody reads four config files side by side.
//
// The example files are what an install copies, so they are the thing
// to check. No build tag: it reads four files.
package release

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// addrLine finds a `key = "host:port"` assignment, ignoring comments.
var addrLine = regexp.MustCompile(`(?m)^\s*(listen_addr|backend_addr|analytics_api_url)\s*=\s*"([^"]*)"`)

// port pulls the port off an address or a URL, and returns "" for
// anything without one.
func port(value string) string {
	value = strings.TrimPrefix(strings.TrimPrefix(value, "http://"), "https://")
	value = strings.TrimSuffix(value, "/")
	i := strings.LastIndex(value, ":")
	if i < 0 {
		return ""
	}
	return value[i+1:]
}

// TestNoTwoShippedDefaultsShareAPort.
//
// analytics_api_url is included deliberately: it is not a port anybody
// binds, it is the panel's copy of one, and a copy that drifts from
// what the API listens on is the same class of two-files-disagree fault
// as the collision this test was written for. So it must match the
// API's listen_addr rather than be unique.
func TestNoTwoShippedDefaultsShareAPort(t *testing.T) {
	root := repoRootFromWD(t)

	type claim struct {
		file  string
		key   string
		value string
	}
	var claims []claim

	for _, name := range []string{
		"config.example.toml",
		"beacon.example.toml",
		"analytics-api.example.toml",
		"panel.example.toml",
	} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range addrLine.FindAllStringSubmatch(string(body), -1) {
			claims = append(claims, claim{file: name, key: m[1], value: m[2]})
		}
	}
	if len(claims) < 6 {
		t.Fatalf("found %d addresses across the example configs, which is fewer than the four services have - is the pattern right?", len(claims))
	}

	// The panel's pointer at the API has to agree with where the API
	// listens. Checked before the uniqueness pass, which would otherwise
	// report the agreement as a collision.
	var apiListen, panelPointsAt string
	for _, c := range claims {
		switch {
		case c.file == "analytics-api.example.toml" && c.key == "listen_addr":
			apiListen = port(c.value)
		case c.key == "analytics_api_url":
			panelPointsAt = port(c.value)
		}
	}
	if apiListen == "" || panelPointsAt == "" {
		t.Fatalf("could not find both the API's listen port (%q) and the panel's pointer at it (%q)", apiListen, panelPointsAt)
	}
	if apiListen != panelPointsAt {
		t.Errorf("the panel reads the API on port %s and the API listens on %s; the panel's site pages will say the numbers cannot be read", panelPointsAt, apiListen)
	}

	seen := map[string]claim{}
	for _, c := range claims {
		if c.key == "analytics_api_url" {
			continue // checked above, and it is a pointer rather than a claim
		}
		p := port(c.value)
		if p == "" {
			t.Errorf("%s: %s = %q has no port", c.file, c.key, c.value)
			continue
		}
		if first, taken := seen[p]; taken {
			t.Errorf("port %s is claimed twice: %s in %s and %s in %s - an operator who edits neither has them fighting",
				p, first.key, first.file, c.key, c.file)
			continue
		}
		seen[p] = c
	}
}

// TestTheComposeFilePublishesOnlyWhatTheInternetNeeds.
//
// In a container the loopback bind is gone. `listen_addr =
// "127.0.0.1:8082"` protects the read API on a server; inside a
// container 127.0.0.1 is that container alone, so the panel could not
// reach the API at all - which is why the entrypoint binds these
// services to the container's own address instead.
//
// What replaces that control is this file: only the collector and the
// beacon are published, because only they are meant to be reached from
// outside. It is one `ports:` line away from being untrue, and the
// failure is a login form and a bearer-token API on the public
// internet - so it is asserted rather than left to review.
//
// Read from the file rather than probed from a running stack. Probing
// proves that nothing happened to be listening; reading proves what the
// file says, which is the thing a customer actually deploys.
func TestTheComposeFilePublishesOnlyWhatTheInternetNeeds(t *testing.T) {
	root := repoRootFromWD(t)
	body := readFile(t, root, "docker/compose.yml")

	var doc struct {
		Services map[string]struct {
			Ports []string `yaml:"ports"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("docker/compose.yml does not parse: %v", err)
	}
	if len(doc.Services) < 4 {
		t.Fatalf("found %d services in docker/compose.yml, which is fewer than this product has", len(doc.Services))
	}

	// Named, not counted. A count passes while somebody swaps which
	// service is exposed.
	mayPublish := map[string]string{
		"collector": "the TLS proxy the internet connects to",
		"beacon":    "the endpoint the page snippet posts to from a visitor's browser",
	}
	for name, svc := range doc.Services {
		if len(svc.Ports) == 0 {
			continue
		}
		if why, ok := mayPublish[name]; !ok {
			t.Errorf("docker/compose.yml publishes %s (%v), which is not meant to be reachable from outside; "+
				"put a TLS-terminating reverse proxy in front of it instead", name, svc.Ports)
		} else {
			t.Logf("%s publishes %v - %s", name, svc.Ports, why)
		}
	}
	for name := range mayPublish {
		if len(doc.Services[name].Ports) == 0 {
			t.Errorf("docker/compose.yml no longer publishes %s; nothing outside can reach it", name)
		}
	}
}

// TestEveryDirectoryAServiceKeepsThingsInIsAVolume.
//
// The upgrader writes the backups, and the example configuration puts
// them under the state directory because "the compose file mounts that as
// a volume". The file did - for the collector and the beacon, and not for
// the upgrader. So a backup went into the container's own layer, and the
// next `docker compose up` after an image update deleted it: the loss a
// backup exists for, at the moment one is most likely to be wanted.
//
// Which service writes which path is read out of the examples, commented
// defaults included, since those are the paths an operator uncomments.
func TestEveryDirectoryAServiceKeepsThingsInIsAVolume(t *testing.T) {
	root := repoRootFromWD(t)
	var doc struct {
		Services map[string]struct {
			Volumes []string `yaml:"volumes"`
		} `yaml:"services"`
		Volumes map[string]any `yaml:"volumes"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, "docker/compose.yml")), &doc); err != nil {
		t.Fatalf("docker/compose.yml does not parse: %v", err)
	}

	kept := regexp.MustCompile(`(?m)^#? ?(\w+) = "(/var/lib/crucible-analytic/[^"]+)"`)
	asked := map[string]bool{}
	for service, example := range map[string]string{
		"collector":     "config.example.toml",
		"beacon":        "beacon.example.toml",
		"analytics-api": "analytics-api.example.toml",
		"panel":         "panel.example.toml",
		"upgrader":      "upgrader.example.toml",
	} {
		for _, m := range kept.FindAllStringSubmatch(readFile(t, root, example), -1) {
			asked[service+" "+m[1]] = true
			inVolume := false
			for _, v := range doc.Services[service].Volumes {
				name, at, _ := strings.Cut(v, ":")
				at = strings.TrimSuffix(at, ":ro")
				if _, named := doc.Volumes[name]; named && strings.HasPrefix(m[2], at+"/") {
					inVolume = true
				}
			}
			if !inVolume {
				t.Errorf("%s keeps %s in %s and docker/compose.yml mounts no volume there "+
					"for the %s service (%v), so the next image update deletes it",
					example, m[1], m[2], service, doc.Services[service].Volumes)
			}
		}
	}
	if !asked["upgrader dir"] {
		t.Fatalf("the backup directory was not among the paths checked (%v), so this asked "+
			"about everything except what was lost", asked)
	}
}

// serviceURLLine finds a [service_urls] entry that points at this
// machine: `api = "http://127.0.0.1:8082/healthz"`. Remote entries (the
// beacon behind the customer's proxy) carry no port of ours to check.
//
// Unanchored, and the quote may be escaped: the wizard's own advice in
// internal/panel/preflight is a Go string that prints such a line.
var serviceURLLine = regexp.MustCompile(`\b(api|beacon|collector)\s*=\s*\\?"https?://(?:127\.0\.0\.1|localhost|\[::1\]):(\d+)/`)

// TestEveryLocalServiceURLPointsAtThatService.
//
// Found on the live rig (H13): panel.example.toml - and the panel.toml
// install.sh writes from it, and the block KURULUM section 9.3 shows -
// said api = "http://127.0.0.1:8081/healthz". 8081 is the beacon's port.
// The setup wizard's "is the api service running" check asked the beacon,
// so with the API stopped it answered "geçti" and "Kurulum devre hazır":
// a handover to a customer whose every chart would say the numbers
// cannot be read. Same class as analytics_api_url above - a pointer that
// drifted from the port it points at.
func TestEveryLocalServiceURLPointsAtThatService(t *testing.T) {
	root := repoRootFromWD(t)
	listenFile := map[string]string{
		"api":       "analytics-api.example.toml",
		"beacon":    "beacon.example.toml",
		"collector": "config.example.toml",
	}
	listens := map[string]string{}
	for svc, file := range listenFile {
		body, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range addrLine.FindAllStringSubmatch(string(body), -1) {
			if m[1] == "listen_addr" {
				listens[svc] = port(m[2])
			}
		}
		if listens[svc] == "" {
			t.Fatalf("no listen_addr in %s", file)
		}
	}

	checked := 0
	for _, name := range []string{"panel.example.toml", "KURULUM.md", "internal/panel/preflight/preflight.go"} {
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range serviceURLLine.FindAllStringSubmatch(string(body), -1) {
			checked++
			if want := listens[m[1]]; m[2] != want {
				t.Errorf("%s: %s points at port %s, and %s listens on %s - the setup wizard's "+
					"check for %s would ask another service", name, m[1], m[2], m[1], want, m[1])
			}
		}
	}
	if checked == 0 {
		t.Fatal("no local [service_urls] entry found in panel.example.toml or KURULUM.md; " +
			"either the example stopped naming one or this pattern stopped matching it")
	}
}

// TestTheSiteDoesNotWaitForInit. Measured with a real daemon: an image
// update whose init failed left the collector created and never started,
// and the customer's site answered nothing until somebody noticed. The
// rule it broke is the collector's own - no database costs the numbers,
// never the site.
func TestTheSiteDoesNotWaitForInit(t *testing.T) {
	compose := readFile(t, repoRootFromWD(t), "docker/compose.yml")
	_, rest, found := strings.Cut(compose, "\n  collector:\n")
	if !found {
		t.Fatal("docker/compose.yml has no collector service")
	}
	service, _, found := strings.Cut(rest, "\n  beacon:\n")
	if !found {
		t.Fatal("the collector is no longer followed by the beacon, so this cannot tell where it ends")
	}
	for line := range strings.Lines(service) {
		if strings.HasPrefix(strings.TrimSpace(line), "depends_on:") {
			t.Error("the collector waits for another service before it starts; an update that " +
				"stops there takes the customer's site down with it")
		}
	}
}

// TestTheStackReadsEveryValueDocumentedForEnv: .env.example is where a
// value is explained and compose.yml is where it takes effect. One that is
// only explained is a setting that does nothing, with a comment saying
// what it does. COMPOSE_PROJECT_NAME is compose's own.
func TestTheStackReadsEveryValueDocumentedForEnv(t *testing.T) {
	root := repoRootFromWD(t)
	compose := readFile(t, root, "docker/compose.yml")
	for _, m := range regexp.MustCompile(`(?m)^([A-Z_]+)=`).FindAllStringSubmatch(readFile(t, root, "docker/.env.example"), -1) {
		if key := m[1]; key != "COMPOSE_PROJECT_NAME" && !strings.Contains(compose, "${"+key) {
			t.Errorf("docker/.env.example documents %s and docker/compose.yml never reads it", key)
		}
	}
	entrypoint := readFile(t, root, "docker/entrypoint.sh")
	for _, m := range regexp.MustCompile(`(?m)^      (CA_[A-Z_]+): `).FindAllStringSubmatch(compose, -1) {
		if !strings.Contains(entrypoint, "${"+m[1]) {
			t.Errorf("docker/compose.yml sets %s and docker/entrypoint.sh never reads it", m[1])
		}
	}
}
