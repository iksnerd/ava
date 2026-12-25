package mlx

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/iksnerd/ava/internal/protocol"
	"github.com/iksnerd/ava/internal/testutil"
)

// mlx-engine's port used to be spelled in five places. Four of them now derive
// it from internal/protocol/protocol.json — server.py and the start script read
// the generated ENGINE_URL, the menu bar app reads the generated Swift constant.
//
// One cannot: mlx-engine/Makefile passes --port to uvicorn, and make cannot
// source a shell file for one word without more machinery than the line is
// worth. That is the honest shape of generation — it covers most consumers,
// not all — so the leftover stays pinned here, and this test fails when it
// DISAGREES with the Go constant rather than when it merely looks wrong.

func enginePort(t *testing.T) string {
	t.Helper()
	i := strings.LastIndex(DefaultServerURL, ":")
	if i < 0 {
		t.Fatalf("DefaultServerURL %q has no port", DefaultServerURL)
	}
	return DefaultServerURL[i+1:]
}

func TestUngeneratedPortSpellingAgreesWithTheConstant(t *testing.T) {
	port := enginePort(t)
	body := string(testutil.RepoFile(t, "mlx-engine", "Makefile"))

	m := regexp.MustCompile(`--port\s+(\d+)`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("mlx-engine/Makefile no longer passes --port to uvicorn — if it " +
			"now reads the generated value, delete this test rather than the check")
	}
	if m[1] != port {
		t.Errorf("mlx-engine/Makefile starts uvicorn on port %s, pkg/mlx.DefaultServerURL "+
			"is %s — `make -C mlx-engine` would bind where no client is looking", m[1], port)
	}
}

// A port quoted in the docs that appears nowhere in the source is stale or
// invented — the failure mode when a service moves and its prose does not.
// The invariant is deliberately weak: it cannot tell which service a sentence
// means, so it only asks that the number exist somewhere in the code. An
// earlier, stronger version asserted every documented port was one this repo
// *binds*, and failed twice on correct docs — once on ava monitor's port,
// once on Ollama's, which this project talks to but does not serve.
func TestEveryPortInTheDocsExistsInTheSource(t *testing.T) {
	root := filepath.Join("..", "..")

	inCode := map[string]bool{}
	portRe := regexp.MustCompile(`(?:127\.0\.0\.1|localhost):(\d+)|--port\s+(\d+)|port=(\d+)`)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			switch name {
			case ".git", ".venv", "node_modules", "bin", ".build":
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(name) {
		case ".go", ".py", ".sh", ".swift":
		default:
			if name != "Makefile" {
				return nil
			}
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, m := range portRe.FindAllStringSubmatch(string(body), -1) {
			for _, g := range m[1:] {
				if g != "" {
					inCode[g] = true
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if !inCode[enginePort(t)] {
		t.Fatalf("the walk found no ports at all (engine port %s missing) — "+
			"the extensions or patterns above stopped matching", enginePort(t))
	}

	docRe := regexp.MustCompile(`(?:127\.0\.0\.1|localhost):(\d+)`)
	for _, doc := range [][]string{{"SECURITY.md"}, {"README.md"}, {"docs", "architecture.md"}, {"docs", "mcp.md"}, {"docs", "monitor.md"}, {"docs", "troubleshooting.md"}} {
		for _, m := range docRe.FindAllStringSubmatch(string(testutil.RepoFile(t, doc...)), -1) {
			if !inCode[m[1]] {
				t.Errorf("%s quotes port %s, which appears in no source file — stale doc",
					filepath.Join(doc...), m[1])
			}
		}
	}
}

// docs/engine-api.md documents what a script may send mlx-engine directly.
// A request field added to server.py and not to the doc is the quiet way that
// contract goes stale, so every field of SpeakRequest, every endpoint and the
// protocol value must appear in it.
func TestEngineAPIDocNamesEveryRequestFieldAndTheProtocol(t *testing.T) {
	server := string(testutil.RepoFile(t, "mlx-engine", "server.py"))
	doc := string(testutil.RepoFile(t, "docs", "engine-api.md"))

	cls := regexp.MustCompile(`(?s)class SpeakRequest\(BaseModel\):(.*?)\n\nclass `).FindStringSubmatch(server)
	if cls == nil {
		t.Fatal("server.py no longer has a SpeakRequest class — update this test with it")
	}
	fields := regexp.MustCompile(`(?m)^    ([a-z_]+): `).FindAllStringSubmatch(cls[1], -1)
	if len(fields) < 4 {
		t.Fatalf("found %d SpeakRequest fields, want at least text, voice, speed, split_pattern", len(fields))
	}
	for _, f := range fields {
		if !strings.Contains(doc, "`"+f[1]+"`") {
			t.Errorf("docs/engine-api.md does not document the /speak field `%s`", f[1])
		}
	}
	for _, r := range regexp.MustCompile(`(?m)^@app\.(?:get|post)\("(/[a-z/]+)"\)`).FindAllStringSubmatch(server, -1) {
		if !strings.Contains(doc, "`"+r[1]+"`") && !strings.Contains(doc, " "+r[1]+"`") {
			t.Errorf("docs/engine-api.md does not document the endpoint %s", r[1])
		}
	}
	if !strings.Contains(doc, protocol.EngineProtocol) {
		t.Errorf("docs/engine-api.md does not name the protocol %q", protocol.EngineProtocol)
	}
}

// server.py forbids unknown fields, so a field the Go client sends and the
// server lacks is a 422, which the speaker hides by falling back to `say`.
func TestEverySpeakFieldSentIsOneTheServerAccepts(t *testing.T) {
	server := string(testutil.RepoFile(t, "mlx-engine", "server.py"))
	cls := regexp.MustCompile(`(?s)class SpeakRequest\(BaseModel\):(.*?)\n\nclass `).FindStringSubmatch(server)
	if cls == nil {
		t.Fatal("server.py no longer has a SpeakRequest class")
	}
	sent := reflect.TypeOf(SpeakOptions{})
	for i := range sent.NumField() {
		name, _, _ := strings.Cut(sent.Field(i).Tag.Get("json"), ",")
		if !regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(name) + `: `).MatchString(cls[1]) {
			t.Errorf("SpeakOptions sends %q, which SpeakRequest does not accept", name)
		}
	}
}
