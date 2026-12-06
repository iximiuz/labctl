package playground

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/labcli"
)

func TestMachineBootLSM(t *testing.T) {
	const playID = "0123456789abcdef01234567"

	tests := []struct {
		name     string
		args     []string
		wantBody map[string]any
		wantErr  string
	}{
		{
			name:     "reboot keeps the lsm by default",
			args:     []string{"reboot", playID, "node-01"},
			wantBody: map[string]any{"action": "machine.reboot", "machine": "node-01"},
		},
		{
			name:     "reboot with an lsm",
			args:     []string{"reboot", playID, "node-01", "--lsm", "selinux-enforcing"},
			wantBody: map[string]any{"action": "machine.reboot", "machine": "node-01", "lsm": "selinux-enforcing"},
		},
		{
			name:     "restart turning the lsm off",
			args:     []string{"restart", playID, "node-01", "--lsm", "none"},
			wantBody: map[string]any{"action": "machine.restart", "machine": "node-01", "lsm": "none"},
		},
		{
			name:    "unsupported lsm",
			args:    []string{"restart", playID, "node-01", "--lsm", "smack"},
			wantErr: `Unsupported --lsm value "smack"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotBody map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/plays/"+playID+"/actions" {
					t.Errorf("unexpected request to %s", r.URL.Path)
				}
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("couldn't decode the request body: %v", err)
				}
				io.WriteString(w, `{}`)
			}))
			defer server.Close()

			cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), io.Discard, io.Discard, "test")
			cli.SetClient(api.NewClient(api.ClientOptions{BaseURL: server.URL, APIBaseURL: server.URL + "/api"}))
			cmd := NewCommand(cli)
			cmd.SetArgs(append([]string{"machine"}, tt.args...))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			err := cmd.Execute()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("Expected error containing %q, got %v", tt.wantErr, err)
				}
				if gotBody != nil {
					t.Errorf("Expected no request, got %v", gotBody)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if !reflect.DeepEqual(gotBody, tt.wantBody) {
				t.Errorf("Expected request body %v, got %v", tt.wantBody, gotBody)
			}
		})
	}
}
