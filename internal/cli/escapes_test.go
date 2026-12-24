package cli

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/examples"
)

// A table on stdout is for a terminal, as stderr is: an escape sequence
// in a file's name or a header, or in what the server says, is written
// out in it and not obeyed (t37, t578).
func TestTablesWriteOutTheirControlCharacters(t *testing.T) {
	aCacheOfItsOwn(t)
	const red, shown = "\x1b[31mred", `\x1b[31mred`
	files := map[string]string{"a.json": bars, "b.json": bars}
	if runtime.GOOS != "windows" {
		// Windows takes no such name.
		files[red+".json"] = bars
	}
	inTempDir(t, files)
	srv := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.RawQuery != "" && r.URL.Path == "/v1/examples" {
			// The diagrams' list is the server's own.
			return false
		}
		switch r.URL.Path {
		case "/v1/examples":
			_, _ = w.Write(must(json.Marshal(append(charts(), examples.Example{Slug: "a", Name: red, Type: "bar", About: red, Width: 600, Height: 400}))))
		case "/v1/capabilities":
			_, _ = w.Write([]byte(`{"version":"\u001b[31mred","plans":{"free":{"a":"\u001b[31mred"}},"notes":["A \u001b[31mred sentence."],"unsupported":["\u001b[31mred"]}`))
		case "/v1/capabilities/keys":
			_, _ = w.Write([]byte(`{"path":"xAxis","keys":["\u001b[31mred"]}`))
		default:
			apitest.Load(t, "validate_clean").Write(w)
		}
		return true
	})
	const table = "day," + red + ",\"two\nlines\"\n2026-01-01,1,2\n2026-01-02,3,4\n"
	tables := map[string]result{
		"examples":            srv.chartshot("examples"),
		"capabilities":        srv.chartshot("capabilities", "--fresh"),
		"capabilities --keys": srv.chartshot("capabilities", "--keys", "xAxis"),
		"csv --columns":       csvIn(table, "--columns"),
		"csv --print":         csvIn(table, "--print"),
	}
	if _, ok := files[red+".json"]; ok {
		tables["validate of two"] = srv.chartshot("validate", red+".json", "b.json")
	}
	for what, r := range tables {
		if r.code != 0 || strings.ContainsRune(r.stdout, 0x1b) || !strings.Contains(r.stdout, shown) {
			t.Errorf("%s: %+v", what, r)
		}
		if strings.HasPrefix(what, "csv") && !strings.Contains(r.stdout, "two lines") {
			t.Errorf("%s: a header of two lines is one: %s", what, r.stdout)
		}
	}
	// A server's address is refused without the password in it.
	r := runEnv(map[string]string{api.EnvBaseURL: "https://kevin:hunter2@charts.example"}, "validate", "b.json")
	if r.code != exitUsage || strings.Contains(r.stderr, "hunter2") || !strings.Contains(r.stderr, "https://...@charts.example") {
		t.Errorf("%+v", r)
	}
}
