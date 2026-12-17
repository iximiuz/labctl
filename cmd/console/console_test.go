package console

import (
	"testing"

	"github.com/iximiuz/labctl/api"
)

func TestBareMachine(t *testing.T) {
	play := &api.Play{Machines: []api.Machine{{Name: "helper-01"}, {Name: "vm-01", Kind: "bare"}, {Name: "vm-02", Kind: "bare"}}}

	for _, tc := range []struct {
		name    string
		play    *api.Play
		machine string
		want    string
		wantErr string
	}{
		{name: "the first bare machine by default", play: play, want: "vm-01"},
		{name: "a named bare machine", play: play, machine: "vm-02", want: "vm-02"},
		{
			name: "a named machine that is not bare", play: play, machine: "helper-01",
			wantErr: "only Bare VMs have a serial console to attach to (for now) - use labctl ssh instead",
		},
		{name: "an unknown machine", play: play, machine: "nope", wantErr: `machine "nope" not found in the playground`},
		{
			name: "no bare machines", play: &api.Play{Machines: []api.Machine{{Name: "helper-01"}}},
			wantErr: "only Bare VMs have a serial console to attach to (for now) - use labctl ssh instead",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := bareMachine(tc.play, tc.machine)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}
