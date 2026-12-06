package pbs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Namespaces returns the paths of the datastore's namespaces, such as "a" and "a/b", without
// the root namespace.
func (c *Client) Namespaces(ctx context.Context, store string) ([]string, error) {
	var list []struct {
		NS string `json:"ns"`
	}
	if err := c.do(ctx, http.MethodGet, "/admin/datastore"+path(store, "namespace"), nil, nil, &list); err != nil {
		return nil, err
	}
	var out []string
	for _, n := range list {
		if n.NS != "" {
			out = append(out, n.NS)
		}
	}
	return out, nil
}

// GetNamespace returns nil if the namespace exists, or ErrNotFound if it or its datastore
// doesn't.
func (c *Client) GetNamespace(ctx context.Context, store, ns string) error {
	list, err := c.Namespaces(ctx, store)
	if err != nil {
		if _, dsErr := c.Datastores().Get(ctx, store); errors.Is(dsErr, ErrNotFound) {
			return fmt.Errorf("namespace %s of datastore %s: %w", ns, store, ErrNotFound)
		}
		return err
	}
	if !slices.Contains(list, ns) {
		return fmt.Errorf("namespace %s of datastore %s: %w", ns, store, ErrNotFound)
	}
	return nil
}

// CreateNamespace creates the namespace ns, such as "a/b". Its parent must exist.
func (c *Client) CreateNamespace(ctx context.Context, store, ns string) error {
	body := map[string]string{"name": ns}
	if i := strings.LastIndex(ns, "/"); i >= 0 {
		body = map[string]string{"parent": ns[:i], "name": ns[i+1:]}
	}
	return c.do(ctx, http.MethodPost, "/admin/datastore"+path(store, "namespace"), nil, body, nil)
}

// DeleteNamespace deletes the namespace if it holds no backups; PBS refuses otherwise. It
// never deletes backups, and refuses to delete a namespace with child namespaces: PBS would
// delete the empty ones with it. A namespace that doesn't exist is no error.
//
// PBS lists only the namespaces that the client may see, but deletes the empty ones below a
// namespace whether the client may see them or not. So the client must see all of them
// (seesBelow).
func (c *Client) DeleteNamespace(ctx context.Context, store, ns string) error {
	if err := c.seesBelow(ctx, store, ns); err != nil {
		return err
	}
	list, err := c.Namespaces(ctx, store)
	if err != nil {
		if _, dsErr := c.Datastores().Get(ctx, store); errors.Is(dsErr, ErrNotFound) {
			return nil
		}
		return err
	}
	if !slices.Contains(list, ns) {
		return nil
	}
	var children []string
	for _, n := range list {
		if strings.HasPrefix(n, ns+"/") {
			children = append(children, n)
		}
	}
	if len(children) > 0 {
		return fmt.Errorf("namespace %s of datastore %s has child namespaces, which would be deleted with it: %s",
			ns, store, strings.Join(children, ", "))
	}
	return c.do(ctx, http.MethodDelete, "/admin/datastore"+path(store, "namespace"), url.Values{"ns": {ns}}, nil, nil)
}

// seesBelow returns an error unless the client sees every namespace below ns. It needs a
// privilege that lets it list namespaces, Datastore.Audit, .Modify or .Backup, on ns,
// propagated, and no ACL entry for its token or the token's user below ns, which could take
// that privilege away there. Finding such entries needs Sys.Audit on /access/acl: PBS shows a
// token without it no entries.
func (c *Client) seesBelow(ctx context.Context, store, ns string) error {
	nsPath := "/datastore/" + store + "/" + ns
	// An ACL path has at most 128 characters, so a longer one has the privileges that its
	// longest ancestor within them propagates.
	aclPath := nsPath
	for len(aclPath) > 128 {
		aclPath = aclPath[:strings.LastIndex(aclPath, "/")]
	}
	privs, err := c.privileges(ctx, aclPath)
	if err != nil {
		return err
	}
	if !privs["Datastore.Audit"] && !privs["Datastore.Modify"] && !privs["Datastore.Backup"] {
		return fmt.Errorf("namespace %s of datastore %s: the API token may not see every namespace below it, "+
			"which PBS would delete with it. It needs Datastore.Audit, Datastore.Modify or Datastore.Backup on %s, "+
			"propagated", ns, store, aclPath)
	}

	if privs, err := c.privileges(ctx, "/access/acl"); err != nil {
		return err
	} else if _, ok := privs["Sys.Audit"]; !ok {
		return fmt.Errorf("namespace %s of datastore %s: the API token needs Sys.Audit on /access/acl to check that "+
			"no ACL entry hides a namespace below it from the token, which PBS would delete with it", ns, store)
	}
	var entries []struct {
		Path string `json:"path"`
		UGID string `json:"ugid"`
	}
	if err := c.do(ctx, http.MethodGet, "/access/acl", url.Values{"path": {aclPath}}, nil, &entries); err != nil {
		return err
	}
	user, _, _ := strings.Cut(c.tokenID, "!")
	for _, e := range entries {
		if strings.HasPrefix(e.Path, nsPath+"/") && (e.UGID == c.tokenID || e.UGID == user) {
			return fmt.Errorf("namespace %s of datastore %s: the ACL entry for %s on %s may hide namespaces below "+
				"it from the API token, which PBS would delete with it", ns, store, e.UGID, e.Path)
		}
	}
	return nil
}

// privileges returns the client's privileges on the path, each with whether it propagates.
func (c *Client) privileges(ctx context.Context, aclPath string) (map[string]bool, error) {
	var perms map[string]map[string]bool
	if err := c.do(ctx, http.MethodGet, "/access/permissions", url.Values{"path": {aclPath}}, nil, &perms); err != nil {
		return nil, err
	}
	return perms[aclPath], nil
}
