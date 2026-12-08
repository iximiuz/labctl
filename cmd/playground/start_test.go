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
		if got := kernelWithLSM(kernel, "none", "", ""); got != nil {
			t.Errorf("Expected no kernel for %+v, got %+v", kernel, *got)
		}
	}
}

func TestKernelWithLSM(t *testing.T) {
	tests := []struct {
		name     string
		kernel   *api.MachineKernel
		lsm      string
		selinux  string
		lockdown string
		want     api.MachineKernel
	}{
		{name: "no kernel", lsm: "yama,apparmor", want: api.MachineKernel{LSM: "yama,apparmor"}},
		{
			name:    "keeps the kernel source",
			kernel:  &api.MachineKernel{Source: "6.12"},
			lsm:     "yama,selinux",
			selinux: "enforcing",
			want:    api.MachineKernel{Source: "6.12", LSM: "yama,selinux", SELinux: "enforcing"},
		},
		{
			name:   "none stands for the default list",
			kernel: &api.MachineKernel{Source: "6.12", LSM: "apparmor"},
			lsm:    "none",
			want:   api.MachineKernel{Source: "6.12"},
		},
		{
			name:     "a mode alone keeps the lsm list",
			kernel:   &api.MachineKernel{LSM: "yama,apparmor"},
			lockdown: "integrity",
			want:     api.MachineKernel{LSM: "yama,apparmor", Lockdown: "integrity"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := api.MachineKernel{}
			if tt.kernel != nil {
				original = *tt.kernel
			}

			got := kernelWithLSM(tt.kernel, tt.lsm, tt.selinux, tt.lockdown)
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
		{name: "lsm with a manifest", args: []string{"docker", "--lsm", "apparmor", "-f", "manifest.yaml"}, wantErr: "and --file"},
		{name: "lockdown with a manifest", args: []string{"docker", "--lockdown", "integrity", "-f", "manifest.yaml"}, wantErr: "and --file"},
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
