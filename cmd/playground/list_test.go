package playground

import (
	"testing"

	"github.com/iximiuz/labctl/api"
)

func TestNameBareVMRuns(t *testing.T) {
	const page = "https://labs.iximiuz.com/bare-vms/"

	plays := []*api.Play{
		{ID: "run of a VM", BareVM: "vm-1", PageURL: page + "vm-1"},
		{ID: "run of a VM with a title of its own", BareVM: "vm-1", Title: "mine", PageURL: page + "vm-1"},
		{ID: "run of a deleted VM", BareVM: "vm-2", PageURL: page + "vm-2"},
		{ID: "playground run", PageURL: "https://labs.iximiuz.com/playgrounds/flexbox/1"},
	}
	nameBareVMRuns(plays, []*api.BareVM{{ID: "vm-1", Title: "Debian 13 VM"}})

	for i, want := range []struct{ title, link string }{
		{"Debian 13 VM", page + "vm-1"},
		{"mine", page + "vm-1"},
		{"", ""},
		{"", "https://labs.iximiuz.com/playgrounds/flexbox/1"},
	} {
		if plays[i].Title != want.title || plays[i].PageURL != want.link {
			t.Errorf("%s: got %q %q, want %q %q", plays[i].ID, plays[i].Title, plays[i].PageURL, want.title, want.link)
		}
	}
}
