package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

const testKey = "cs_test_Q1w2E3r4T5y6U7i8O9p0"

// runEnv runs chartshot with the environment given.
func runEnv(env map[string]string, argv ...string) result {
	return runEnvIn(env, "", argv...)
}

// runEnvIn runs chartshot with the environment and the stdin given.
func runEnvIn(env map[string]string, stdin string, argv ...string) result {
	var out, errb bytes.Buffer
	code := Main(context.Background(), argv, Env{
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(k string) string { return env[k] },
	})
	return result{code, out.String(), errb.String()}
}

// aConfigOfItsOwn points the user's config directory, on every system, at
// a directory of the test's own, and returns where the credentials file
// is in it.
func aConfigOfItsOwn(t *testing.T) cred.File {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
	path := cred.DefaultPath()
	if !strings.HasPrefix(path, home) {
		t.Fatalf("the credentials file is at %s, outside %s", path, home)
	}
	return cred.File{Path: path}
}

// leaks is whether out holds the key, or any eight characters of it.
func leaks(out string) bool {
	for i := 0; i+8 <= len(testKey); i++ {
		if strings.Contains(out, testKey[i:i+8]) {
			return true
		}
	}
	return false
}

func TestAKeyFromTheEnvironmentGoesWithEveryRequest(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	aCacheOfItsOwn(t)
	srv := serveRecorded(t, "validate_clean", "render_clean", "validate_clean", "capabilities")
	env := map[string]string{api.EnvBaseURL: srv.url, cred.EnvKey: testKey}
	for _, argv := range [][]string{
		{"validate", "option.json"},
		{"render", "option.json", "-o", "chart.png"},
		{"url", "option.json"},
		{"capabilities", "--fresh"},
	} {
		if r := runEnv(env, argv...); r.code != 0 || leaks(r.stdout+r.stderr) {
			t.Errorf("%q: %+v", argv, r)
		}
	}
	sent := srv.requests()
	if len(sent) != 4 {
		t.Fatalf("%d requests", len(sent))
	}
	for _, s := range sent {
		if s.auth != "Bearer "+testKey {
			t.Errorf("%s went with Authorization %q", s.path, s.auth)
		}
	}
}

func TestAKeyFromTheFileGoesToItsServerAlone(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	file := aConfigOfItsOwn(t)
	srv := serveRecorded(t, "validate_clean")
	if err := file.Save("http://127.0.0.1:1", cred.NewKey("a-key-for-another-server")); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{api.EnvBaseURL: srv.url}
	runEnv(env, "validate", "option.json")
	if err := file.Save(srv.url, cred.NewKey(testKey)); err != nil {
		t.Fatal(err)
	}
	runEnv(env, "validate", "option.json")
	// The environment's key comes first.
	env[cred.EnvKey] = "the-environments-key-0000"
	runEnv(env, "validate", "option.json")

	want := []string{"", "Bearer " + testKey, "Bearer the-environments-key-0000"}
	sent := srv.requests()
	if len(sent) != len(want) {
		t.Fatalf("%d requests", len(sent))
	}
	for i, s := range sent {
		if s.auth != want[i] {
			t.Errorf("request %d went with %q, want %q", i, s.auth, want[i])
		}
	}
}

func TestAKeyNeverGoesOverPlainHTTPToAnotherMachine(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	// 192.0.2.0/24 is for documentation: nothing answers there, and the
	// refusal comes before anything is sent, so nothing is waited for.
	env := map[string]string{api.EnvBaseURL: "http://192.0.2.1:4000", cred.EnvKey: testKey}
	r := runEnv(env, "validate", "option.json", "--timeout", "2")
	if r.code != exitcode.Auth.Int() || !strings.Contains(r.stderr, "(key_over_http)") ||
		!strings.Contains(r.stderr, "the key from CHARTSHOT_KEY would go to 192.0.2.1:4000 over http") || leaks(r.stderr) {
		t.Errorf("%+v", r)
	}
	// To this machine it goes: the fake server is on loopback, over http.
	srv := serveRecorded(t, "validate_clean")
	env[api.EnvBaseURL] = srv.url
	if r := runEnv(env, "validate", "option.json"); r.code != 0 || srv.requests()[0].auth != "Bearer "+testKey {
		t.Errorf("loopback: %+v, %+v", r, srv.requests())
	}
}

func TestARefusedKeyIsExit8AndSaysWhichKey(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	file := aConfigOfItsOwn(t)
	srv := serveRecorded(t, "unauthorized")
	env := map[string]string{api.EnvBaseURL: srv.url, cred.EnvKey: testKey}
	r := runEnv(env, "validate", "option.json")
	if r.code != exitcode.Auth.Int() || !strings.Contains(r.stderr, "\nthe key from CHARTSHOT_KEY was refused: correct it, or unset it\n") || leaks(r.stderr) {
		t.Errorf("environment: %+v", r)
	}
	if err := file.Save(srv.url, cred.NewKey(testKey)); err != nil {
		t.Fatal(err)
	}
	delete(env, cred.EnvKey)
	r = runEnv(env, "validate", "option.json")
	if r.code != exitcode.Auth.Int() || !strings.Contains(r.stderr, "\nthe key from "+file.Path+" was refused: correct it, or take it out of that file\n") || leaks(r.stderr) {
		t.Errorf("file: %+v", r)
	}
	o := parseObject(t, "--json", runEnv(env, "validate", "option.json", "--json"))
	if o.Exit != exitcode.Auth.Int() || leaks(o.raw) || !strings.Contains(o.raw, `"hint":"the key from `) {
		t.Errorf("--json: %s", o.raw)
	}
}

func TestACredentialsFileOthersCanReadIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes; Windows checks the ACL, in internal/cred")
	}
	inTempDir(t, map[string]string{"option.json": bars})
	file := aConfigOfItsOwn(t)
	srv := serveRecorded(t, "validate_clean")
	if err := file.Save(srv.url, cred.NewKey(testKey)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file.Path, 0o644); err != nil {
		t.Fatal(err)
	}
	r := runEnv(map[string]string{api.EnvBaseURL: srv.url}, "validate", "option.json")
	if r.code != exitcode.Auth.Int() || !strings.Contains(r.stderr, "(credentials_unsafe)\nrun: chmod 600 "+shell.Word(file.Path)+"\n") || leaks(r.stderr) {
		t.Errorf("%+v", r)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests sent with a file others can read", n)
	}
}

// No command prints the key: each one run with a key set, as text and
// as JSON, against a server that answers and one that refuses the key.
func TestNoCommandPrintsTheKey(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "data.csv": "month,n\nJan,1\n"})
	aCacheOfItsOwn(t)
	runs := map[string][]string{
		"render":       {"render", "option.json", "-o", "chart.png"},
		"validate":     {"validate", "option.json"},
		"url":          {"url", "option.json", "--markdown"},
		"examples":     {"examples", "bar"},
		"csv":          {"csv", "data.csv"},
		"panels":       {"panels", "option.json", "option.json"},
		"thin":         {"thin", "option.json", "-n", "4"},
		"capabilities": {"capabilities", "--fresh"},
		"skill":        {"skill", "--all"},
		"mcp":          {"mcp"},
		"version":      {"version"},
		"help":         {"help", "render"},
	}
	for _, c := range table {
		if runs[c.Name] == nil {
			t.Errorf("command %s is not run here", c.Name)
		}
	}
	answers := serveTheGuide(t)
	refuses := serveRecorded(t, "unauthorized")
	for _, base := range []string{answers, refuses.url} {
		env := map[string]string{api.EnvBaseURL: base, cred.EnvKey: testKey}
		for name, argv := range runs {
			for _, asJSON := range []bool{false, true} {
				args := argv
				if asJSON {
					args = append(append([]string{}, argv...), "--json")
				}
				// mcp is asked to draw and to check, so the key is sent.
				if r := runEnvIn(env, mcpCalls, args...); leaks(r.stdout + r.stderr) {
					t.Errorf("%s %q printed the key", name, args)
				}
			}
		}
	}
	if len(refuses.requests()) == 0 || refuses.requests()[0].auth != "Bearer "+testKey {
		t.Errorf("the key was not sent: %+v", refuses.requests())
	}
}

// mcpCalls is a session that draws a chart and checks one, in the
// 2025-06-18 revision.
var mcpCalls = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"render_chart","arguments":{"option":` + bars + `}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"validate_chart","arguments":{"option":` + bars + `}}}
`

// url --html measures a diagram as its link draws when opened, with no
// key, so with the mark a key's plan may leave off: measured with the
// key, it said a height 18 pixels short (t280). The check goes with the
// key. Where this machine's keyless quota is spent, the key's drawing is
// measured.
func TestURLMeasuresADiagramAsItsLinkDraws(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	aConfigOfItsOwn(t)
	srv := serveDiagram(t, "validate_diagram_clean")
	env := map[string]string{api.EnvBaseURL: srv.url, cred.EnvKey: testKey}
	if r := runEnv(env, "url", "hello.mmd", "--html"); r.code != 0 || !strings.HasSuffix(r.stdout, `" width="450" height="277" alt="`+helloDescribed+`">`+"\n") {
		t.Errorf("%+v", r)
	}
	if sent := srv.requests(); len(sent) != 2 || sent[0].path != "/v1/validate" || sent[0].auth != "Bearer "+testKey ||
		sent[1].path != "/v1/diagram" || sent[1].auth != "" {
		t.Errorf("sent %+v", sent)
	}

	limited, drawn, checked := apitest.Load(t, "rate_limited"), apitest.Load(t, "diagram_png"), apitest.Load(t, "validate_diagram_clean")
	var auths []string
	spent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		auths = append(auths, r.URL.Path+" "+auth)
		switch {
		case r.URL.Path == "/v1/validate":
			checked.Write(w)
		case auth == "":
			limited.Write(w)
		default:
			drawn.Write(w)
		}
	}))
	defer spent.Close()
	env[api.EnvBaseURL] = spent.URL
	if r := runEnv(env, "url", "hello.mmd", "--html", "--no-retry"); r.code != 0 || !strings.Contains(r.stdout, `height="277"`) ||
		len(auths) != 3 || auths[1] != "/v1/diagram " || auths[2] != "/v1/diagram Bearer "+testKey {
		t.Errorf("a spent quota: %+v; %q", r, auths)
	}
	// With no key there is no second way to ask: each try is waited for,
	// and all of them went out twice (t579).
	delete(env, cred.EnvKey)
	auths = nil
	if r := runEnv(env, "url", "hello.mmd", "--html", "--no-retry"); r.code != exitcode.Limit.Int() || r.stdout != "" || len(auths) != 2 {
		t.Errorf("a spent quota and no key: %+v; %q", r, auths)
	}
}
