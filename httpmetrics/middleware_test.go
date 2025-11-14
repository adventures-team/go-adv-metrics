package httpmetrics_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/adventures-team/go-adv-metrics/httpmetrics"
	advmetricsset "github.com/adventures-team/go-adv-metrics/set"
)

// validMetrics checks that both user requests are counted as a single path
var validMetrics = regexp.MustCompile(`(?m:^http_request_duration_seconds_count{.*path="/user/posts".*\s2$)`)

func TestHTTPMetrics(t *testing.T) {
	m := http.NewServeMux()
	ms := advmetricsset.New()
	mw := httpmetrics.New(ms, httpmetrics.WithPathCleaner(removeUser))
	srv := httptest.NewServer(m)
	cli := srv.Client()
	hnd := http.HandlerFunc(httpHandler)

	defer srv.Close()

	m.Handle("GET /{user}/posts", mw(hnd))

	get(t, cli, srv.URL, "alice")
	get(t, cli, srv.URL, "bob")

	buf := &bytes.Buffer{}

	ms.WritePrometheus(buf)

	if !validMetrics.MatchReader(buf) {
		t.Fatal("metrics doesn't match:", buf.String())
	}
}

func httpHandler(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("hello, " + r.PathValue("user")))
}

func removeUser(path string) string {
	if path == "" {
		return ""
	}

	_, path, _ = strings.Cut(path[1:], "/")

	return "/user/" + path
}

func get(t *testing.T, cli *http.Client, srvURL, user string) {
	uri, err := url.JoinPath(srvURL, user, "posts")
	if err != nil {
		t.Fatal("JoinPath:", err)
	}

	resp, err := cli.Get(uri)
	if err != nil {
		t.Fatalf("GET %s: %v", uri, err)
	}

	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: wrong status code: %d", uri, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s: read body: %v", uri, err)
	}

	if !bytes.Equal(body, []byte("hello, "+user)) {
		t.Fatalf("GET %s: wrong body: %s", uri, body)
	}
}
