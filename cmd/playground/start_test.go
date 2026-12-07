package playground

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/labcli"
)

// The API rejects an empty kernel, so a kernel left with nothing to say must go.
func TestKernelWithLSMNoneLeavesNoEmptyKernel(t *testing.T) {
	for _, kernel := range []*api.MachineKernel{nil, {LSM: "apparmor"}} {
		if got := kernelWithLSM(kernel, "none"); got != nil {
			t.Errorf("Expected no kernel for %+v, got %+v", kernel, *got)
		}
	}
}

func TestKernelWithLSM(t *testing.T) {
	tests := []struct {
		name   string
		kernel *api.MachineKernel
		lsm    string
		want   api.MachineKernel
	}{
		{name: "no kernel", lsm: "apparmor", want: api.MachineKernel{LSM: "apparmor"}},
		{
			name:   "keeps the kernel source",
			kernel: &api.MachineKernel{Source: "6.12"},
			lsm:    "selinux-enforcing",
			want:   api.MachineKernel{Source: "6.12", LSM: "selinux-enforcing"},
		},
		{
			name:   "none turns the lsm off",
			kernel: &api.MachineKernel{Source: "6.12", LSM: "apparmor"},
			lsm:    "none",
			want:   api.MachineKernel{Source: "6.12"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := api.MachineKernel{}
			if tt.kernel != nil {
				original = *tt.kernel
			}

			got := kernelWithLSM(tt.kernel, tt.lsm)
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("Expected %+v, got %+v", tt.want, *got)
			}
			if tt.kernel != nil && !reflect.DeepEqual(*tt.kernel, original) {
				t.Errorf("Expected the playground's kernel to stay %+v, got %+v", original, *tt.kernel)
			}
		})
	}
}

func TestStartLSMFlagValidation(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "unsupported lsm", args: []string{"docker", "--lsm", "smack"}, wantErr: `Unsupported --lsm value "smack"`},
		{name: "lsm with a manifest", args: []string{"docker", "--lsm", "apparmor", "-f", "manifest.yaml"}, wantErr: "--lsm and --file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cli := labcli.NewCLI(io.NopCloser(strings.NewReader("")), io.Discard, io.Discard, "test")
			cmd := NewCommand(cli)
			cmd.SetArgs(append([]string{"start"}, tt.args...))
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Expected error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}
