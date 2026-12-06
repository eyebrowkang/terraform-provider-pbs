package pbs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// fakeNamespaces serves the namespaces of the datastore "main" and the client's privileges
// on the path it's asked for. It records the path of the permission check and the deleted
// namespace.
type fakeNamespaces struct {
	namespaces []string
	privs      map[string]bool
	permPath   string
	deleted    string
}

func (f *fakeNamespaces) client(t *testing.T) *Client {
	return newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api2/json/access/permissions":
			f.permPath = r.URL.Query().Get("path")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{f.permPath: f.privs}})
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
	f := &fakeNamespaces{namespaces: []string{"a", "a/b", "c"}, privs: map[string]bool{"Datastore.Modify": true}}
	if err := f.client(t).DeleteNamespace(context.Background(), "main", "a/b"); err != nil {
		t.Fatal(err)
	}
	if f.permPath != "/datastore/main/a/b" || f.deleted != "a/b" {
		t.Errorf("checked %q, deleted %q", f.permPath, f.deleted)
	}
}

func TestDeleteNamespaceWithChildren(t *testing.T) {
	f := &fakeNamespaces{namespaces: []string{"a", "a/b", "a/b/c", "ab"}, privs: map[string]bool{"Datastore.Audit": true}}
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
	for name, privs := range map[string]map[string]bool{
		"not propagated":        {"Datastore.Modify": false, "Datastore.Audit": false},
		"no privilege to list":  {"Datastore.Read": true, "Datastore.Prune": true},
		"no privilege, no path": nil,
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeNamespaces{namespaces: []string{"a"}, privs: privs}
			err := f.client(t).DeleteNamespace(context.Background(), "main", "a")
			if err == nil || !strings.Contains(err.Error(), "may not see every namespace below it") {
				t.Errorf("err = %v", err)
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
	f := &fakeNamespaces{namespaces: []string{ns}, privs: map[string]bool{"Datastore.Backup": true}}
	if err := f.client(t).DeleteNamespace(context.Background(), "main", ns); err != nil {
		t.Fatal(err)
	}
	if want := "/datastore/main/" + ns[:strings.LastIndex(ns, "/")]; f.permPath != want {
		t.Errorf("checked %q, want %q", f.permPath, want)
	}
}
