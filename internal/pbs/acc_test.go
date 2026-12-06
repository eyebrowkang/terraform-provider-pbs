package pbs

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// accClient returns a client for the PBS that the PBS_* environment variables name. The test
// is skipped unless TF_ACC is set (testacc/run.sh sets all of them).
func accClient(t *testing.T) *Client {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test: set TF_ACC, or run testacc/run.sh")
	}
	c, err := New(Config{
		Endpoint:    os.Getenv("PBS_ENDPOINT"),
		APIToken:    os.Getenv("PBS_API_TOKEN"),
		Fingerprint: os.Getenv("PBS_FINGERPRINT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAccVersion(t *testing.T) {
	v, err := accClient(t).Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(v.Version, "4.") {
		t.Errorf("version = %+v, want 4.x", v)
	}
}

// The status codes for a missing object, which notFound relies on (docs/design.md, Errors).
func TestAccMissingObjectStatus(t *testing.T) {
	c := accClient(t)
	for _, tc := range []struct {
		method, path string
		status       int
		message      string
	}{
		{http.MethodGet, "/config/prune/missing", http.StatusBadRequest, "no such prune 'missing'"},
		{http.MethodGet, "/config/remote/missing", http.StatusBadRequest, "no such remote 'missing'"},
		{http.MethodDelete, "/config/remote/missing", http.StatusNotFound, "remote 'missing' does not exist."},
		{http.MethodGet, "/config/datastore/missing", http.StatusBadRequest, "no such datastore 'missing'"},
		{http.MethodDelete, "/config/datastore/missing", http.StatusNotFound, "datastore 'missing' does not exist."},
		{http.MethodGet, "/access/users/missing@pbs", http.StatusBadRequest, "no such user 'missing@pbs'"},
		{http.MethodDelete, "/access/users/missing@pbs", http.StatusBadRequest, "user 'missing@pbs' does not exist."},
	} {
		err := c.do(context.Background(), tc.method, tc.path, nil, nil, nil)
		var pbsErr *Error
		if !errors.As(err, &pbsErr) {
			t.Errorf("%s %s: err = %v, want *Error", tc.method, tc.path, err)
			continue
		}
		if pbsErr.StatusCode != tc.status || pbsErr.Message != tc.message {
			t.Errorf("%s %s: error = %+v", tc.method, tc.path, pbsErr)
		}
	}
}

// aclRole is a role on a path.
type aclRole struct {
	path, role string
	propagate  bool
}

// restrictedClient returns a client for a new user's new token. The user and the token have
// the given roles.
func restrictedClient(t *testing.T, c *Client, user string, roles ...aclRole) *Client {
	t.Helper()
	ctx := context.Background()
	// PBS rereads user.cfg and acl.cfg only when their mtime changes, so it may miss a write in
	// the same clock tick as the one before: wait a tick before each.
	write := func(method, path string, body, result any) {
		t.Helper()
		time.Sleep(10 * time.Millisecond)
		if err := c.do(ctx, method, path, nil, body, result); err != nil {
			t.Fatal(err)
		}
	}
	write(http.MethodPost, "/access/users", map[string]any{"userid": user}, nil)
	var token struct {
		Value string `json:"value"`
	}
	write(http.MethodPost, "/access/users/"+user+"/token/t", map[string]any{}, &token)
	for _, authID := range []string{user, user + "!t"} {
		for _, r := range roles {
			write(http.MethodPut, "/access/acl", map[string]any{"path": r.path, "role": r.role, "auth-id": authID, "propagate": r.propagate}, nil)
		}
	}
	restricted, err := New(Config{
		Endpoint:    os.Getenv("PBS_ENDPOINT"),
		APIToken:    user + "!t:" + token.Value,
		Fingerprint: os.Getenv("PBS_FINGERPRINT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return restricted
}

// PBS lists only the namespaces that the client may see, but deletes the empty ones below a
// namespace whether the client may see them or not. DeleteNamespace refuses unless the client
// sees all of them.
func TestAccDeleteNamespaceUnseenChild(t *testing.T) {
	ctx := context.Background()
	c := accClient(t)
	for _, tc := range []struct {
		name  string
		roles []aclRole
		want  string
	}{
		{
			// The token may delete the namespace (Datastore.Modify on its parent) and see it,
			// but nothing below it: its roles don't propagate.
			name: "acc-hide",
			roles: []aclRole{
				{"/datastore/fixture", "DatastoreAdmin", false},
				{"/datastore/fixture/acc-hide", "Audit", false},
			},
			want: "may not see every namespace below it",
		},
		{
			// The token may do anything on the datastore, but nothing on the child.
			name: "acc-deny",
			roles: []aclRole{
				{"/datastore/fixture", "DatastoreAdmin", true},
				{"/access/acl", "Audit", false},
				{"/datastore/fixture/acc-deny/child", "NoAccess", false},
			},
			want: "on /datastore/fixture/acc-deny/child may hide namespaces",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, ns := range []string{tc.name, tc.name + "/child"} {
				if err := c.CreateNamespace(ctx, "fixture", ns); err != nil {
					t.Fatal(err)
				}
			}
			restricted := restrictedClient(t, c, tc.name+"@pbs", tc.roles...)

			seen, err := restricted.Namespaces(ctx, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(seen, tc.name) || slices.Contains(seen, tc.name+"/child") {
				t.Errorf("the restricted token sees %q, want %s without its child", seen, tc.name)
			}
			if err := restricted.DeleteNamespace(ctx, "fixture", tc.name); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if err := c.GetNamespace(ctx, "fixture", tc.name+"/child"); err != nil {
				t.Errorf("the child: %v", err)
			}
		})
	}
}
