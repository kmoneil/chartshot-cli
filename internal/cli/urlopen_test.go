package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/cred"
)

// opener is a server that checks an option as validate_clean answers,
// and answers a link's GET with status and an image, keeping each
// request's path and key.
func opener(t *testing.T, status int, image []byte) (url string, asked func() []sentRequest) {
	t.Helper()
	checked := apitest.Load(t, "validate_clean")
	var mu sync.Mutex
	var sent []sentRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent = append(sent, sentRequest{path: r.URL.Path, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		if r.URL.Path == "/v1/validate" {
			checked.Write(w)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(status)
		_, _ = w.Write(image)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []sentRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]sentRequest(nil), sent...)
	}
}

// url -o FILE writes what the link draws beside the link printed,
// opened with no key as a reader's browser opens it (t380): what a
// wiki's reader would see was asked for, from the link itself.
func TestURLWritesWhatTheLinkDraws(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": docsOption})
	image := recordedImage(t, "render_clean")
	base, asked := opener(t, http.StatusOK, image)
	env := map[string]string{api.EnvBaseURL: base, cred.EnvKey: testKey}
	r := runEnv(env, "url", "option.json", "-o", "seen.png")
	if r.code != 0 || !strings.HasPrefix(r.stdout, base+"/v1/chart.png?w=600&h=400&c=") ||
		!strings.Contains(r.stderr, "chartshot url: wrote seen.png, ") || !strings.Contains(r.stderr, "what the link draws, opened as a reader opens it, with no key; that counted as a draw") {
		t.Fatalf("%+v", r)
	}
	if got, _ := os.ReadFile("seen.png"); string(got) != string(image) {
		t.Error("seen.png is not what the link answered")
	}
	sent := asked()
	if len(sent) != 2 || sent[0].path != "/v1/validate" || sent[0].auth == "" || sent[1].path != "/v1/chart.png" || sent[1].auth != "" {
		t.Errorf("checked with the key, opened without it: %+v", sent)
	}
	// A refusal a keyless reader is shown, an image of it, is written,
	// said, and exits 4.
	base, _ = opener(t, http.StatusUnprocessableEntity, image)
	r = runEnv(map[string]string{api.EnvBaseURL: base}, "url", "option.json", "-o", "seen.png")
	if r.code != 4 || !strings.Contains(r.stderr, "the link shows a reader an image of its refusal in the chart's place, 422 Unprocessable Entity, opened with no key as a reader's browser opens it: seen.png holds it, ") {
		t.Errorf("a refusal: %+v", r)
	}
}

// What is wrong with url's -o is said before anything is sent.
func TestURLOutputMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": docsOption, "d.mmd": "flowchart LR\n  A --> B\n"})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"option.json", "-o", "-"}, "-o writes what the link draws to a file, and stdout is the link: name a file"},
		{[]string{"option.json", "-o", "seen.json"}, "-o seen.json names an option's file, and url writes what the link draws"},
		{[]string{"option.json", "-o", "seen.svg"}, "-o seen.svg names an SVG, and the link draws a PNG: give --svg, or name the file seen.png"},
		{[]string{"option.json", "--txt", "-o", "seen.png"}, "-o seen.png names a PNG, and the link draws text: name the file seen.txt"},
		{[]string{"option.json", "--html", "--dark", "-o", "seen.png"}, "-o writes what one link draws, and --dark prints two"},
		{[]string{"d.mmd", "-o", "d.gif"}, "-o d.gif names a GIF, and a diagram's link draws a PNG, an SVG or text: name the file d.png"},
	} {
		if r := chartshot(append([]string{"url"}, c.args...)...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}
