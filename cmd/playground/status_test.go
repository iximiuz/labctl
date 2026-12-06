package playground

import (
	"bytes"
	"strings"
	"testing"

	"github.com/iximiuz/labctl/api"
)

func TestPlayStatusView_MachineLSM(t *testing.T) {
	view := newPlayStatusView(&api.Play{
		ID: "0123456789abcdef01234567",
		Machines: []api.Machine{
			{Name: "node-01", Kernel: &api.MachineKernel{Source: "6.12", LSM: "selinux-enforcing"}},
			{Name: "node-02", Kernel: &api.MachineKernel{Source: "6.12"}},
			{Name: "node-03"},
		},
	})

	if got := []string{view.Machines[0].LSM, view.Machines[1].LSM, view.Machines[2].LSM}; got[0] != "selinux-enforcing" || got[1] != "" || got[2] != "" {
		t.Errorf("Unexpected machine LSMs: %v", got)
	}

	var out bytes.Buffer
	printStatusTable(&out, view)
	if !strings.Contains(out.String(), "node-01= lsm=selinux-enforcing, node-02=, node-03=\n") {
		t.Errorf("Unexpected status table:\n%s", out.String())
	}
}
