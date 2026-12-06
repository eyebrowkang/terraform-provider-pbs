package pbs

import (
	"context"
	"net/http"
)

// Remote is another PBS that sync jobs pull from or push to, /config/remote/{name}.
// PBS doesn't return the password.
type Remote struct {
	Name         string  `json:"name"`
	Host         string  `json:"host"`
	Port         *int64  `json:"port,omitempty"`
	AuthID       string  `json:"auth-id"`
	Password     *string `json:"password,omitempty" pbs:"keep"`
	Fingerprint  *string `json:"fingerprint,omitempty"`
	Comment      *string `json:"comment,omitempty"`
	UseNodeProxy *bool   `json:"use-node-proxy,omitempty"`
}

// Remotes are the remotes.
func (c *Client) Remotes() Section[Remote] {
	return newSection[Remote](c, "/config/remote", "name")
}

// ScanRemote logs in to the remote with its credentials and returns the names of its
// datastores.
func (c *Client) ScanRemote(ctx context.Context, name string) ([]string, error) {
	var stores []struct {
		Store string `json:"store"`
	}
	if err := c.do(ctx, http.MethodGet, "/config/remote"+path(name, "scan"), nil, nil, &stores); err != nil {
		return nil, err
	}
	names := make([]string, len(stores))
	for i, s := range stores {
		names[i] = s.Store
	}
	return names, nil
}
