package api

import (
	"context"
	"net/url"
	"slices"
)

// BareVM is a VM of the user's own: it boots off its disk with nothing of the
// platform inside. A run of one on its own is a play (see Play.BareVM).
type BareVM struct {
	ID string `json:"id"`

	Title      string        `json:"title"`
	Image      string        `json:"image"` // the boot or system image the VM was created with
	CPUCount   int           `json:"cpuCount"`
	RAMSize    string        `json:"ramSize"`
	NestedVirt bool          `json:"nestedVirt,omitempty"`
	Drives     []BareVMDrive `json:"drives"`

	// The boot image (the source of one of the drives) the next start of the VM boots off - this once.
	BootImage string `json:"bootImage,omitempty"`

	// The playground the VM is started in, if it came in one (an image that needs a helper machine).
	HomePlayground string `json:"homePlayground,omitempty"`

	// The play the VM is running in, if any - and its playground, unless the VM runs on its own.
	Play       string `json:"play,omitempty"`
	Playground string `json:"playground,omitempty"`

	// Whether the run the VM is in keeps what's on its disks.
	Persistent bool `json:"persistent,omitempty"`

	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
	InstallerStartedAt string `json:"installerStartedAt,omitempty"`
	LastStartedAt      string `json:"lastStartedAt,omitempty"`
}

// BareVMDrive is the system disk of a bare VM (its first drive), another disk,
// or a boot image. A disk that has data on it has a snapshot it's restored from.
type BareVMDrive struct {
	Source   string          `json:"source,omitempty"`
	Origin   string          `json:"origin,omitempty"` // what a disk restored from its snapshot was made from
	Snapshot *RemoteSnapshot `json:"snapshot,omitempty"`
	Mount    string          `json:"mount,omitempty"`
	Size     string          `json:"size,omitempty"`
}

// BareVMImage is what a bare VM is created with: a boot image (an installer,
// attached next to a blank system disk) or a system image (what the system
// disk is made of).
type BareVMImage struct {
	Kind  string `json:"kind"` // boot-image | system-image
	Name  string `json:"name"`
	Title string `json:"title"`

	// A VM of the image comes in a playground of its own, with a helper machine to set it up from.
	NeedsHelper bool `json:"needsHelper,omitempty"`
}

type CreateBareVMRequest struct {
	Image      string `json:"image"`
	Title      string `json:"title,omitempty"`
	CPUCount   int    `json:"cpuCount"`
	RAMSize    string `json:"ramSize"`
	DiskSize   string `json:"diskSize,omitempty"` // default: the image's
	NestedVirt bool   `json:"nestedVirt,omitempty"`

	// The playground a VM of an image that needs a helper comes in (ignored for the other images).
	PlaygroundName string `json:"playgroundName,omitempty"`
}

// UpdateBareVMRequest changes what is set in it - the drives of a VM that is not running only.
type UpdateBareVMRequest struct {
	Title string `json:"title,omitempty"`

	// The boot image (one of the drives) the next start of the VM boots off - "" for none.
	BootImage *string `json:"bootImage,omitempty"`

	// All the drives, in the order the VM sees them in: the ones it has (as they
	// came), new blank disks (a size), and boot images (a source).
	Drives []BareVMDrive `json:"drives,omitempty"`
}

// CloneBareVM makes another VM of a VM that is not running: the same machine,
// with a copy of its disks.
func (c *Client) CloneBareVM(ctx context.Context, id string) (*BareVM, error) {
	var vm BareVM
	return &vm, c.PostInto(ctx, "/bare-vms/"+pathSegment(id)+"/clone", nil, nil, nil, &vm)
}

func (c *Client) CreateBareVM(ctx context.Context, req CreateBareVMRequest) (*BareVM, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var vm BareVM
	return &vm, c.PostInto(ctx, "/bare-vms", nil, nil, body, &vm)
}

// DeleteBareVM deletes a VM that is not running, with all that is on its disks -
// or (force) one that is running on its own, too: it's destroyed without being stopped.
func (c *Client) DeleteBareVM(ctx context.Context, id string, force bool) error {
	var query url.Values
	if force {
		query = url.Values{"force": {"true"}}
	}

	resp, err := c.Delete(ctx, "/bare-vms/"+pathSegment(id), query, nil)
	if err != nil {
		return err
	}
	resp.Body.Close()

	return nil
}

func (c *Client) GetBareVM(ctx context.Context, id string) (*BareVM, error) {
	var vm BareVM
	return &vm, c.GetInto(ctx, "/bare-vms/"+pathSegment(id), nil, nil, &vm)
}

// ListBareVMImages lists the images a bare VM can be created with.
func (c *Client) ListBareVMImages(ctx context.Context) ([]*BareVMImage, error) {
	var sources []*BareVMImage
	if err := c.GetInto(ctx, "/sources", nil, nil, &sources); err != nil {
		return nil, err
	}

	return slices.DeleteFunc(sources, func(s *BareVMImage) bool {
		return s.Kind != "boot-image" && s.Kind != "system-image"
	}), nil
}

func (c *Client) ListBareVMs(ctx context.Context) ([]*BareVM, error) {
	var vms []*BareVM
	return vms, c.GetInto(ctx, "/bare-vms", nil, nil, &vms)
}

func (c *Client) UpdateBareVM(ctx context.Context, id string, req UpdateBareVMRequest) (*BareVM, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var vm BareVM
	return &vm, c.PatchInto(ctx, "/bare-vms/"+pathSegment(id), nil, nil, body, &vm)
}
