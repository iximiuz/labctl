package portforward

import (
	"testing"

	"github.com/iximiuz/labctl/api"
)

func TestTunnelMachine(t *testing.T) {
	mixed := &api.Play{Machines: []api.Machine{{Name: "vm-01", Kind: "bare"}, {Name: "helper-01"}}}
	bare := &api.Play{Machines: []api.Machine{{Name: "vm-01", Kind: "bare"}}}

	for _, tc := range []struct {
		name    string
		play    *api.Play
		machine string
		want    string
		wantErr string
	}{
		{name: "defaults to the first machine that is not bare", play: mixed, want: "helper-01"},
		{name: "a named machine", play: mixed, machine: "helper-01", want: "helper-01"},
		{name: "a named bare machine", play: mixed, machine: "vm-01", wantErr: "couldn't start tunnel: not supported for Bare VMs"},
		{name: "bare machines alone", play: bare, wantErr: "couldn't start tunnel: not supported for Bare VMs"},
		{name: "an unknown machine", play: mixed, machine: "vm-02", wantErr: `machine "vm-02" not found in the playground`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TunnelMachine(tc.play, tc.machine)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
