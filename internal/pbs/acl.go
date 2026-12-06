package pbs

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// ACLEntry is one entry of the access control list: a role for a user or an API token on a
// path, such as DatastoreBackup for pve@pbs!backup on /datastore/main. Path, auth ID and role
// identify it.
type ACLEntry struct {
	Path   string `json:"path"`
	AuthID string `json:"auth-id"`
	Role   string `json:"role"`
	// Propagate is whether the role also applies below the path.
	Propagate bool `json:"propagate"`
}

// GetACLEntry returns the entry, or ErrNotFound. Reading the entries of other users and
// their tokens needs Sys.Audit on /access/acl.
func (c *Client) GetACLEntry(ctx context.Context, path, authID, role string) (ACLEntry, error) {
	var list []struct {
		Path      string `json:"path"`
		UGID      string `json:"ugid"`
		UGIDType  string `json:"ugid_type"`
		RoleID    string `json:"roleid"`
		Propagate bool   `json:"propagate"`
	}
	query := url.Values{"path": {path}, "exact": {"true"}}
	if err := c.do(ctx, http.MethodGet, "/access/acl", query, nil, &list); err != nil {
		return ACLEntry{}, err
	}
	for _, e := range list {
		if e.Path == path && e.UGIDType == "user" && e.UGID == authID && e.RoleID == role {
			return ACLEntry{Path: path, AuthID: authID, Role: role, Propagate: e.Propagate}, nil
		}
	}
	return ACLEntry{}, fmt.Errorf("ACL entry %s for %s on %s: %w", role, authID, path, ErrNotFound)
}

// SetACLEntry creates the entry, or sets whether it propagates.
func (c *Client) SetACLEntry(ctx context.Context, e ACLEntry) error {
	return c.do(ctx, http.MethodPut, "/access/acl", nil, e, nil)
}

// DeleteACLEntry deletes the entry. An entry that doesn't exist is no error.
func (c *Client) DeleteACLEntry(ctx context.Context, path, authID, role string) error {
	body := map[string]any{"path": path, "auth-id": authID, "role": role, "delete": true}
	return c.do(ctx, http.MethodPut, "/access/acl", nil, body, nil)
}
