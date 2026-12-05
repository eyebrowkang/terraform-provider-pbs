package pbs

import (
	"context"
	"net/http"
)

// Version is the server's version.
type Version struct {
	// Version is the major and minor version, such as "4.2".
	Version string `json:"version"`
	// Release is the release within the minor version, such as "15".
	Release string `json:"release"`
	RepoID  string `json:"repoid"`
}

// Version returns the server's version. Any valid API token may read it.
func (c *Client) Version(ctx context.Context) (Version, error) {
	var v Version
	err := c.do(ctx, http.MethodGet, "/version", nil, nil, &v)
	return v, err
}
