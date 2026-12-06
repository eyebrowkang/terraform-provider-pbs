package pbs

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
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
