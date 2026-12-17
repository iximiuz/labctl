package portforward

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/config"
	"github.com/iximiuz/labctl/internal/labcli"
)

// A forward to a bare machine that can't be (a local one to anything but a port
// of the machine itself) is refused before it's saved on the play.
func TestUnsupportedPortForwardToBareMachineSavesNothing(t *testing.T) {
	const playID = "0123456789abcdef01234567"

	for _, tc := range []struct {
		name     string
		machines string
		args     []string
	}{
		{"a named bare machine", `[{"name":"vm-01","kind":"bare"},{"name":"helper-01"}]`, []string{"-m", "vm-01"}},
		{"bare machines alone", `[{"name":"vm-01","kind":"bare"}]`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/plays/"+playID {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				fmt.Fprintf(w, `{"id":%q,"machines":%s}`, playID, tc.machines)
			}))
			defer server.Close()

			cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), io.Discard, io.Discard, "test")
			cli.SetConfig(&config.Config{})
			cli.SetClient(api.NewClient(api.ClientOptions{BaseURL: server.URL, APIBaseURL: server.URL + "/api"}))
			cmd := NewCommand(cli)
			cmd.SetArgs(append([]string{playID, "-L", "8080:80", "-L", "127.0.0.1:9090:10.0.0.1:90"}, tc.args...))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			want := "Couldn't forward 10.0.0.1:90: a local forwarding is only supported to a port of the machine itself for Bare VMs."
			if err := cmd.Execute(); err == nil || err.Error() != want {
				t.Fatalf("got error %v, want the refusal", err)
			}
		})
	}
}
