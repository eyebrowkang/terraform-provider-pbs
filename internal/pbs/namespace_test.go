package pbs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// fakeNamespaces serves the namespaces of the datastore "main", the client's privileges on
// the namespace and on /access/acl, and the ACL entries. It records the path of the namespace
// permission check and the deleted namespace.
type fakeNamespaces struct {
	namespaces []string
	privs      map[string]bool
	aclPrivs   map[string]bool
	acl        []map[string]any
	permPath   string
	deleted    string
}

// canAudit are the privileges on /access/acl that let the client read every ACL entry.
var canAudit = map[string]bool{"Sys.Audit": false}

func (f *fakeNamespaces) client(t *testing.T) *Client {
	return newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api2/json/access/permissions":
			path, privs := r.URL.Query().Get("path"), f.aclPrivs
			if path != "/access/acl" {
				f.permPath, privs = path, f.privs
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{path: privs}})
		case r.URL.Path == "/api2/json/access/acl":
			if got := r.URL.Query().Get("path"); got != f.permPath {
				t.Errorf("ACL entries read below %q, want %q", got, f.permPath)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": f.acl})
		case r.URL.Path == "/api2/json/admin/datastore/main/namespace" && r.Method == http.MethodGet:
			list := []map[string]string{{"ns": ""}}
			for _, ns := range f.namespaces {
				list = append(list, map[string]string{"ns": ns})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.URL.Path == "/api2/json/admin/datastore/main/namespace" && r.Method == http.MethodDelete:
			f.deleted = r.URL.Query().Get("ns")
			_, _ = io.WriteString(w, `{"data":{}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	})
}

func TestDeleteNamespace(t *testing.T) {
	f := &fakeNamespaces{
		namespaces: []string{"a", "a/b", "c"},
		privs:      map[string]bool{"Datastore.Modify": true},
		aclPrivs:   canAudit,
		// Entries on the namespace itself, or for others, don't hide anything from the token.
		acl: []map[string]any{
			{"path": "/datastore/main/a/b", "ugid": "root@pam!test", "roleid": "Audit"},
			{"path": "/datastore/main/a/b/x", "ugid": "other@pbs", "roleid": "NoAccess"},
		},
	}
	if err := f.client(t).DeleteNamespace(context.Background(), "main", "a/b"); err != nil {
		t.Fatal(err)
	}
	if f.permPath != "/datastore/main/a/b" || f.deleted != "a/b" {
		t.Errorf("checked %q, deleted %q", f.permPath, f.deleted)
	}
}

func TestDeleteNamespaceWithChildren(t *testing.T) {
	f := &fakeNamespaces{
		namespaces: []string{"a", "a/b", "a/b/c", "ab"},
		privs:      map[string]bool{"Datastore.Audit": true},
		aclPrivs:   canAudit,
	}
	err := f.client(t).DeleteNamespace(context.Background(), "main", "a")
	if err == nil || !strings.Contains(err.Error(), "child namespaces, which would be deleted with it: a/b, a/b/c") {
		t.Errorf("err = %v", err)
	}
	if f.deleted != "" {
		t.Errorf("deleted %q", f.deleted)
	}
}

// PBS lists only the namespaces that the client may see, and deletes the ones it may not.
func TestDeleteNamespaceUnseenChildren(t *testing.T) {
	propagated := map[string]bool{"Datastore.Modify": true}
	for name, tc := range map[string]struct {
		f    fakeNamespaces
		want string
	}{
		"not propagated": {
			fakeNamespaces{privs: map[string]bool{"Datastore.Modify": false, "Datastore.Audit": false}, aclPrivs: canAudit},
			"may not see every namespace below it",
		},
		"no privilege to list": {
			fakeNamespaces{privs: map[string]bool{"Datastore.Read": true, "Datastore.Prune": true}, aclPrivs: canAudit},
			"may not see every namespace below it",
		},
		"no privilege": {
			fakeNamespaces{aclPrivs: canAudit},
			"may not see every namespace below it",
		},
		"can't read the ACL": {
			fakeNamespaces{privs: propagated, aclPrivs: map[string]bool{"Permissions.Modify": true}},
			"needs Sys.Audit on /access/acl",
		},
		"an entry for the token below": {
			fakeNamespaces{privs: propagated, aclPrivs: canAudit, acl: []map[string]any{
				{"path": "/datastore/main/a/x", "ugid": "root@pam!test", "roleid": "NoAccess"},
			}},
			"the ACL entry for root@pam!test on /datastore/main/a/x may hide namespaces",
		},
		"an entry for the token's user below": {
			fakeNamespaces{privs: propagated, aclPrivs: canAudit, acl: []map[string]any{
				{"path": "/datastore/main/a/x/y", "ugid": "root@pam", "roleid": "NoAccess"},
			}},
			"the ACL entry for root@pam on /datastore/main/a/x/y may hide namespaces",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := tc.f
			f.namespaces = []string{"a"}
			err := f.client(t).DeleteNamespace(context.Background(), "main", "a")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if f.deleted != "" {
				t.Errorf("deleted %q", f.deleted)
			}
		})
	}
}

// An ACL path has at most 128 characters: a longer namespace has its ancestor's privileges.
func TestDeleteNamespaceLongPath(t *testing.T) {
	ns := strings.Repeat("x", 30) + "/" + strings.Repeat("y", 30) + "/" + strings.Repeat("z", 30) + "/" + strings.Repeat("w", 30)
	f := &fakeNamespaces{namespaces: []string{ns}, privs: map[string]bool{"Datastore.Backup": true}, aclPrivs: canAudit}
	if err := f.client(t).DeleteNamespace(context.Background(), "main", ns); err != nil {
		t.Fatal(err)
	}
	if want := "/datastore/main/" + ns[:strings.LastIndex(ns, "/")]; f.permPath != want {
		t.Errorf("checked %q, want %q", f.permPath, want)
	}
}
