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
func (c *Client) DeleteNamespace(ctx context.Context, store, ns string) error {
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
