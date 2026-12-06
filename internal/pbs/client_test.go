package pbs

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const testToken = "root@pam!test:c2b1d3a8-7c1e-4a43-9a43-3c5d6b1f0e21"

// newTestServer starts a TLS server and returns a client pinned to its certificate.
func newTestServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	c, err := New(Config{
		Endpoint:    srv.URL,
		APIToken:    testToken,
		Fingerprint: formatFingerprint(sha256.Sum256(srv.Certificate().Raw)),
		UserAgent:   "test-agent",
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDoSendsAuthenticatedJSON(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("Authorization"), "PBSAPIToken="+testToken; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		if got := r.Header.Get("User-Agent"); got != "test-agent" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		if r.Method != http.MethodPut || r.URL.Path != "/api2/json/config/prune/job1" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("x"); got != "y z" {
			t.Errorf("query x = %q", got)
		}
		b, _ := io.ReadAll(r.Body)
		if string(b) != `{"keep-last":3}` {
			t.Errorf("body = %s", b)
		}
		_, _ = io.WriteString(w, `{"data":{"answer":42}}`)
	})

	var out struct {
		Answer int `json:"answer"`
	}
	body := map[string]int{"keep-last": 3}
	err := c.do(context.Background(), http.MethodPut, "/config/prune/job1", url.Values{"x": {"y z"}}, body, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Answer != 42 {
		t.Errorf("answer = %d", out.Answer)
	}
}

func TestDoGetSendsNoBody(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Content-Type"); got != "" {
			t.Errorf("Content-Type = %q, want none", got)
		}
		if r.ContentLength > 0 {
			t.Errorf("ContentLength = %d", r.ContentLength)
		}
		_, _ = io.WriteString(w, `{"data":null}`)
	})
	if err := c.do(context.Background(), http.MethodGet, "/x", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDoKeepsPBSErrorMessage(t *testing.T) {
	msg := "parameter verification failed:\n- 'keep-weekly': value must have a minimum value of 1 (got -1)"
	c := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, msg+"\n")
	})

	err := c.do(context.Background(), http.MethodPut, "/config/prune/job1", nil, map[string]int{}, nil)
	var pbsErr *Error
	if !errors.As(err, &pbsErr) {
		t.Fatalf("err = %v, want *Error", err)
	}
	if pbsErr.StatusCode != http.StatusBadRequest || pbsErr.Message != msg {
		t.Errorf("error = %+v", pbsErr)
	}
	want := "PUT /config/prune/job1 returned HTTP 400: " + msg
	if err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestDoRejectsUndecodableData(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":"not a number"}`)
	})
	var out int
	err := c.do(context.Background(), http.MethodGet, "/x", nil, nil, &out)
	var syntaxErr *json.UnmarshalTypeError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("err = %v, want a decoding error", err)
	}
}

func TestFingerprintMismatchFails(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)

	other := strings.Repeat("00:", 31) + "00"
	c, err := New(Config{Endpoint: srv.URL, APIToken: testToken, Fingerprint: other})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Version(context.Background())
	if err == nil || !strings.Contains(err.Error(), "expected "+other) {
		t.Fatalf("err = %v, want a fingerprint mismatch", err)
	}
}

func TestSystemCAsRejectSelfSignedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request reached the server")
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{Endpoint: srv.URL, APIToken: testToken})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Version(context.Background()); err == nil {
		t.Fatal("a self-signed certificate was accepted without a fingerprint")
	}
}

func TestVersion(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/version" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":{"release":"15","repoid":"bce28e9f","version":"4.2"}}`)
	})
	v, err := c.Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v != (Version{Version: "4.2", Release: "15", RepoID: "bce28e9f"}) {
		t.Errorf("version = %+v", v)
	}
}

func TestParseEndpoint(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"https://pbs.example.com:8007", "https://pbs.example.com:8007/api2/json"},
		{"https://pbs.example.com:8007/", "https://pbs.example.com:8007/api2/json"},
		{"https://example.com/pbs", "https://example.com/pbs/api2/json"},
		{"https://[2001:db8::1]:8007", "https://[2001:db8::1]:8007/api2/json"},
		{"http://pbs:8007", ""},
		{"pbs:8007", ""},
		{"https://", ""},
		{"https://user@pbs:8007", ""},
		{"https://pbs:8007?x=1", ""},
		{"https://pbs:8007#x", ""},
	} {
		got, err := parseEndpoint(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Errorf("parseEndpoint(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("parseEndpoint(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestCheckAPIToken(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{testToken, true},
		{"pve@pbs!backup:secret", true},
		{"root@pam!test", false},
		{"root@pam:secret", false},
		{"root!test:secret", false},
		{"root@pam!test:", false},
		{"root@pam!test:sec ret", false},
		{"ro ot@pam!test:secret", false},
	} {
		err := checkAPIToken(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("checkAPIToken(%q) = %v, want ok=%v", tc.in, err, tc.ok)
		}
		if err != nil && strings.Contains(err.Error(), tc.in) {
			t.Errorf("checkAPIToken(%q) repeats the token in its error: %v", tc.in, err)
		}
	}
}

func TestParseFingerprint(t *testing.T) {
	valid := "16:5a:53:40:09:41:21:10:52:85:c1:95:ec:e9:12:f9:1c:19:69:1f:69:3b:9e:21:af:36:63:65:27:b0:88:28"
	fp, err := parseFingerprint(valid)
	if err != nil {
		t.Fatal(err)
	}
	if formatFingerprint(fp) != valid {
		t.Errorf("round trip = %s", formatFingerprint(fp))
	}
	if _, err := parseFingerprint(strings.ToUpper(valid)); err != nil {
		t.Errorf("upper case: %v", err)
	}
	for _, in := range []string{
		"",
		strings.ReplaceAll(valid, ":", ""),
		valid + ":00",
		strings.Replace(valid, "16", "1", 1),
		strings.Replace(valid, "16", "zz", 1),
	} {
		if _, err := parseFingerprint(in); err == nil {
			t.Errorf("parseFingerprint(%q) succeeded", in)
		}
	}
}
