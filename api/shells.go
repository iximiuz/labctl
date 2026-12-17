package api

import (
	"context"
)

type Shell struct {
	ID string `json:"id"`

	PlayID string `json:"playId"`

	Machine string `json:"machine"`

	User string `json:"user"`

	Hostname string `json:"hostname"`

	AccessMode AccessMode `json:"access"`

	URL string `json:"url"`

	// LoginURL opens a session with the shell (one-time use) - present when asked for.
	LoginURL string `json:"loginUrl,omitempty"`
}

const ShellKindConsole = "console"

type ExposeShellRequest struct {
	Machine string     `json:"machine"`
	User    string     `json:"user,omitempty"`
	Access  AccessMode `json:"access,omitempty"`

	// Kind is empty for a regular (SSH) shell, or ShellKindConsole for the
	// serial console of a bare machine.
	Kind string `json:"kind,omitempty"`

	GenerateLoginURL bool `json:"generateLoginUrl,omitempty"`
}

func (c *Client) ExposeShell(ctx context.Context, id string, req ExposeShellRequest) (*Shell, error) {
	body, err := toJSONBody(req)
	if err != nil {
		return nil, err
	}

	var resp Shell
	return &resp, c.PostInto(ctx, "/plays/"+id+"/shells", nil, nil, body, &resp)
}

func (c *Client) ListShells(ctx context.Context, id string) ([]*Shell, error) {
	var resp []*Shell
	return resp, c.GetInto(ctx, "/plays/"+id+"/shells", nil, nil, &resp)
}

func (c *Client) UnexposeShell(ctx context.Context, id string, shellID string) error {
	_, err := c.Delete(ctx, "/plays/"+id+"/shells/"+shellID, nil, nil)
	return err
}
