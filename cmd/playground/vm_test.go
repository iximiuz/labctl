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
	"github.com/iximiuz/labctl/internal/config"
	"github.com/iximiuz/labctl/internal/labcli"
)

func TestVMRequests(t *testing.T) {
	const vmID = "0123456789abcdef01234567"

	// A VM with a system disk, a disk, and a boot image.
	vm := `{"id":"` + vmID + `","title":"Debian VM","drives":[` +
		`{"snapshot":{"id":"snap-1"},"mount":"/","size":"20GiB"},` +
		`{"snapshot":{"id":"snap-2"},"size":"10GiB"},` +
		`{"source":"debian-13"}]}`

	tests := []struct {
		name        string
		args        []string
		wantRequest string // method, path, and query of the last request
		wantBody    map[string]any
	}{
		{
			name:        "create with the defaults",
			args:        []string{"create", "debian-13"},
			wantRequest: "POST /api/bare-vms",
			wantBody:    map[string]any{"image": "debian-13", "cpuCount": float64(2), "ramSize": "2GiB"},
		},
		{
			name: "create with everything",
			args: []string{"create", "ubuntu-24.04", "--title", "Box", "--cpu-count", "4", "--ram-size", "8GiB",
				"--disk-size", "40GiB", "--nested-virt", "--playground-name", "my-box"},
			wantRequest: "POST /api/bare-vms",
			wantBody: map[string]any{
				"image": "ubuntu-24.04", "title": "Box", "cpuCount": float64(4), "ramSize": "8GiB",
				"diskSize": "40GiB", "nestedVirt": true, "playgroundName": "my-box",
			},
		},
		{
			name:        "update the title",
			args:        []string{"update", vmID, "--title", "Box"},
			wantRequest: "PATCH /api/bare-vms/" + vmID,
			wantBody:    map[string]any{"title": "Box"},
		},
		{
			name:        "update to boot off no image",
			args:        []string{"update", vmID, "--boot-image", ""},
			wantRequest: "PATCH /api/bare-vms/" + vmID,
			wantBody:    map[string]any{"bootImage": ""},
		},
		{
			name:        "update the drives",
			args:        []string{"update", vmID, "--drives", "1,0,disk:5GiB,image:alpine-3.25"},
			wantRequest: "PATCH /api/bare-vms/" + vmID,
			wantBody: map[string]any{"drives": []any{
				map[string]any{"snapshot": map[string]any{"id": "snap-2", "leaseId": ""}, "mount": "/", "size": "10GiB"},
				map[string]any{"snapshot": map[string]any{"id": "snap-1", "leaseId": ""}, "size": "20GiB"},
				map[string]any{"size": "5GiB"},
				map[string]any{"source": "alpine-3.25"},
			}},
		},
		{
			name:        "clone",
			args:        []string{"clone", vmID},
			wantRequest: "POST /api/bare-vms/" + vmID + "/clone",
		},
		{
			name:        "delete without confirmation",
			args:        []string{"delete", vmID, "--force"},
			wantRequest: "DELETE /api/bare-vms/" + vmID + "?force=true",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				gotRequest string
				gotBody    map[string]any
			)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotRequest = r.Method + " " + r.URL.RequestURI()
				gotBody = nil
				if r.Method == http.MethodPost || r.Method == http.MethodPatch {
					json.NewDecoder(r.Body).Decode(&gotBody)
				}
				io.WriteString(w, vm)
			}))
			defer server.Close()

			cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), io.Discard, io.Discard, "test")
			cli.SetConfig(&config.Config{BaseURL: "https://labs.example.com"})
			cli.SetClient(api.NewClient(api.ClientOptions{BaseURL: server.URL, APIBaseURL: server.URL + "/api"}))
			cmd := NewVMCommand(cli)
			cmd.SetArgs(tt.args)

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if gotRequest != tt.wantRequest {
				t.Errorf("Expected request %q, got %q", tt.wantRequest, gotRequest)
			}
			if !reflect.DeepEqual(gotBody, tt.wantBody) {
				t.Errorf("Expected request body %v, got %v", tt.wantBody, gotBody)
			}
		})
	}
}

func TestVMDrivesOutOfRange(t *testing.T) {
	current := []api.BareVMDrive{{Mount: "/", Size: "20GiB"}}

	for _, spec := range []string{"1", "-1", "first", "snapshot:1"} {
		if _, err := vmDrives(current, []string{"0", spec}); err == nil || !strings.Contains(err.Error(), "invalid drive") {
			t.Errorf("Expected an invalid drive error for %q, got %v", spec, err)
		}
	}
}

func TestVMStatus(t *testing.T) {
	stopped := []api.BareVMDrive{{Snapshot: &api.RemoteSnapshot{ID: "snap-1"}, Mount: "/"}}

	tests := []struct {
		vm   api.BareVM
		want string
	}{
		{api.BareVM{Play: "play-1", Playground: "my-box", Drives: stopped}, "RUNNING in my-box"},
		{api.BareVM{Play: "play-1", Drives: stopped}, "RUNNING"},
		{api.BareVM{Drives: stopped}, "STOPPED"},
		{api.BareVM{Drives: []api.BareVMDrive{{Mount: "/"}, {Source: "debian-13"}}}, "NOT STARTED"},
	}

	for _, tt := range tests {
		if got := vmStatus(&tt.vm); got != tt.want {
			t.Errorf("Expected %q for %+v, got %q", tt.want, tt.vm, got)
		}
	}
}
