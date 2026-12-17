package playground

import (
	"encoding/json"
	"fmt"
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
			args:     []string{"reboot", playID, "node-01", "--lsm", "yama,selinux"},
			wantBody: map[string]any{"action": "machine.reboot", "machine": "node-01", "lsm": "yama,selinux"},
		},
		{
			name:     "reboot with a grace period",
			args:     []string{"reboot", playID, "node-01", "--grace-period", "5m"},
			wantBody: map[string]any{"action": "machine.reboot", "machine": "node-01", "gracePeriod": float64(300)},
		},
		{
			name:     "stop leaves the grace period to the server by default",
			args:     []string{"stop", playID, "node-01"},
			wantBody: map[string]any{"action": "machine.stop", "machine": "node-01"},
		},
		{
			name:     "stop with no grace period",
			args:     []string{"stop", playID, "node-01", "--grace-period", "0s"},
			wantBody: map[string]any{"action": "machine.stop", "machine": "node-01", "gracePeriod": float64(0)},
		},
		{
			name:     "restart with the default lsm list",
			args:     []string{"restart", playID, "node-01", "--lsm", "none"},
			wantBody: map[string]any{"action": "machine.restart", "machine": "node-01", "lsm": "none"},
		},
		{
			name:     "reboot into a boot image",
			args:     []string{"reboot", playID, "vm-01", "--boot-image", "debian-13"},
			wantBody: map[string]any{"action": "machine.reboot", "machine": "vm-01", "bootImage": "debian-13"},
		},
		{
			name:     "restart from a boot image",
			args:     []string{"restart", playID, "vm-01", "--boot-image", "debian-13"},
			wantBody: map[string]any{"action": "machine.restart", "machine": "vm-01", "bootImage": "debian-13"},
		},
		{
			name:     "reset",
			args:     []string{"reset", playID, "vm-01"},
			wantBody: map[string]any{"action": "machine.reset", "machine": "vm-01"},
		},
		{
			name:     "start the installer",
			args:     []string{"start-installer", playID, "vm-01"},
			wantBody: map[string]any{"action": "machine.installer.start", "machine": "vm-01", "reboot": false},
		},
		{
			name:     "start the installer of a machine that is past its boot menu",
			args:     []string{"start-installer", playID, "vm-01", "--reboot"},
			wantBody: map[string]any{"action": "machine.installer.start", "machine": "vm-01", "reboot": true},
		},
		{
			name: "start the installer with extra kernel arguments",
			args: []string{"start-installer", playID, "vm-01", "--kernel-args", "auto=true url=http://10.0.0.2/preseed.cfg"},
			wantBody: map[string]any{
				"action": "machine.installer.start", "machine": "vm-01", "reboot": false,
				"kernelArgs": "auto=true url=http://10.0.0.2/preseed.cfg",
			},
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

func TestMachineSSHKeyRotate(t *testing.T) {
	const playID = "0123456789abcdef01234567"

	key := "ssh-ed25519 OLDKEY vm-01"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/plays/" + playID + "/machines/vm-01/ssh-key":
			fmt.Fprintf(w, `{"publicKey":%q}`, key)
		case "POST /api/plays/" + playID + "/actions":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["action"] != "machine.ssh-key.rotate" || body["machine"] != "vm-01" {
				t.Errorf("unexpected action: %v (%v)", body, err)
			}
			key = "ssh-ed25519 NEWKEY vm-01"
			io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	var out, aux strings.Builder
	cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), &out, &aux, "test")
	cli.SetClient(api.NewClient(api.ClientOptions{BaseURL: server.URL, APIBaseURL: server.URL + "/api"}))
	cmd := NewCommand(cli)
	cmd.SetArgs([]string{"machine", "ssh-key", playID, "vm-01", "--rotate"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if out.String() != "ssh-ed25519 NEWKEY vm-01\n" {
		t.Errorf("Expected the new key, got %q", out.String())
	}
	for _, want := range []string{"echo 'ssh-ed25519 NEWKEY vm-01' >> ~/.ssh/authorized_keys", "grep -vF 'OLDKEY' ~/.ssh/authorized_keys"} {
		if !strings.Contains(aux.String(), want) {
			t.Errorf("Expected the instructions to contain %q, got:\n%s", want, aux.String())
		}
	}
}
