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

// PBS answers a request for a missing object with HTTP 400 and a message, not 404. The
// provider relies on this (docs/design.md, Errors).
func TestAccMissingObjectIs400(t *testing.T) {
	err := accClient(t).do(context.Background(), http.MethodGet, "/config/prune/missing", nil, nil, nil)
	var pbsErr *Error
	if !errors.As(err, &pbsErr) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if pbsErr.StatusCode != http.StatusBadRequest || pbsErr.Message != "no such prune 'missing'" {
		t.Errorf("error = %+v", pbsErr)
	}
}
