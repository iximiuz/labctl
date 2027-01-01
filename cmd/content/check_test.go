package content

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/config"
	"github.com/iximiuz/labctl/internal/labcli"
)

func TestCheckFetch(t *testing.T) {
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	for _, file := range []struct{ name, body string }{
		{"run.json", "{}"},
		{"1/run.log", "Started (play ID: play-1)\nFAIL the first time\n"},
		{"1/artifacts/tasks.txt", "first"},
		{"2/run.log", "Started (play ID: play-2)\n"},
		{"2/artifacts/tasks.txt", "second"},
		{"2/artifacts/../../../../evil.txt", "evil"},
	} {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: file.name, Mode: 0o644, Size: int64(len(file.body))}))
		_, err := io.WriteString(tw, file.body)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())

	server := newCheckServer(t, map[string]string{
		"GET /api/content-checks/batches/b1": `{"id":"b1","runs":[
			{"id":"r1","kind":"lesson","name":"course/module/lesson","tier":"free","status":"passed","flaky":true,"attempt":2,"region":"eu","unlisted":true,"flags":["outdated"]},
			{"id":"r2","kind":"lesson","name":"course/module/other","tier":"free","status":"passed","attempt":1}
		]}`,
		"GET /api/content-checks/runs/r1/archive": archive.String(),
	})

	dir := filepath.Join(t.TempDir(), "nested", "out")
	_, err := runCheckCommand(server, "check", "fetch", "--batch", "b1", "--dir", dir)
	require.NoError(t, err)

	for file, want := range map[string]string{
		"logs/free-course.module.lesson.log":                      "Started (play ID: play-2)\n",
		"logs/free-course.module.lesson.attempt-1.log":            "Started (play ID: play-1)\nFAIL the first time\n",
		"artifacts/free-course.module.lesson/tasks.txt":           "second",
		"artifacts/free-course.module.lesson.attempt-1/tasks.txt": "first",
	} {
		got, err := os.ReadFile(filepath.Join(dir, file))
		require.NoError(t, err)
		require.Equal(t, want, string(got), file)
	}

	summary, err := os.ReadFile(filepath.Join(dir, "SUMMARY.md"))
	require.NoError(t, err)
	for _, want := range []string{"passed (flaky)", "Content: not listed, outdated", "Region: eu", "Playgrounds: play-1", "FAIL the first time", "Playgrounds: play-2"} {
		require.Contains(t, string(summary), want)
	}

	// Nothing may be written outside the folder.
	entries, err := os.ReadDir(filepath.Dir(filepath.Dir(dir)))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.NoFileExists(t, filepath.Join(filepath.Dir(dir), "evil.txt"))
}

func TestCheckWarnings(t *testing.T) {
	passed := `{"id":"r1","kind":"challenge","name":"docker-101","tier":"free","status":"passed","warnings":["premium on the site"]}`
	failed := `{"id":"r2","kind":"challenge","name":"docker-102","tier":"free","status":"failed","reason":"timed out","warnings":["wrong region"]}`
	server := newCheckServer(t, map[string]string{
		"GET /api/content-checks/runs":    `[` + passed + `,` + failed + `]`,
		"GET /api/content-checks/runs/r1": passed,
	})

	out, err := runCheckCommand(server, "check", "list")
	require.NoError(t, err)
	require.Contains(t, out, "premium on the site")
	require.Contains(t, out, "timed out; wrong region")

	out, err = runCheckCommand(server, "check", "show", "r1")
	require.NoError(t, err)
	require.Contains(t, out, "warnings:\n  - premium on the site\n")
}

func TestCheckLabels(t *testing.T) {
	for want, run := range map[string]api.ContentCheckRun{
		"":                     {Published: true},
		"draft":                {},
		"not listed":           {Unlisted: true},
		"outdated":             {Published: true, Flags: []string{"outdated"}},
		"not listed, outdated": {Unlisted: true, Flags: []string{"outdated"}},
	} {
		require.Equal(t, want, checkLabels(&run))
	}
}

func TestCheckStartRegion(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		io.WriteString(w, `{"id":"b1"}`)
	}))
	defer server.Close()

	_, err := runCheckCommand(server, "check", "start", "challenge", "docker-101", "--region", "ap")
	require.NoError(t, err)
	require.JSONEq(t, `{"kind":"challenge","name":"docker-101","region":"ap"}`, body)
}

func TestCheckStartWait(t *testing.T) {
	for _, tc := range []struct {
		status  string
		wantErr bool
	}{
		{"passed", false},
		{"skipped", false},
		{"failed", true},
	} {
		t.Run(tc.status, func(t *testing.T) {
			run := `{"id":"r1","kind":"challenge","name":"docker-101","tier":"free","attempt":1,"status":"` + tc.status + `","finishedAt":"2026-12-30T00:00:00Z"}`
			server := newCheckServer(t, map[string]string{
				"POST /api/content-checks/runs":   `{"id":"b1","runs":[` + run + `]}`,
				"GET /api/content-checks/runs/r1": run,
			})

			out, err := runCheckCommand(server, "check", "start", "challenge", "docker-101", "--wait")
			require.Equal(t, tc.wantErr, err != nil, "error: %v", err)
			require.Contains(t, out, "r1")
		})
	}
}

func newCheckServer(t *testing.T, responses map[string]string) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func runCheckCommand(server *httptest.Server, args ...string) (string, error) {
	var stdout bytes.Buffer
	cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), &stdout, io.Discard, "test")
	cli.SetClient(api.NewClient(api.ClientOptions{
		BaseURL: server.URL, APIBaseURL: server.URL + "/api",
		SessionID: "session", AccessToken: "token",
	}))
	cli.SetConfig(&config.Config{BaseURL: server.URL})
	cmd := NewCommand(cli)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), err
}
