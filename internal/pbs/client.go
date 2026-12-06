// Package pbs is a client for the REST API of Proxmox Backup Server.
//
// It takes and returns Go values and knows nothing about Terraform.
package pbs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Config is what New needs to reach a server.
type Config struct {
	// Endpoint is the server's URL, such as https://pbs.example.com:8007.
	Endpoint string
	// APIToken is an API token and its secret: user@realm!name:secret.
	APIToken string
	// Fingerprint is the SHA-256 fingerprint of the server's certificate, written as PBS
	// shows it (aa:bb:...). When it's set, the certificate is checked against it instead of
	// the system's CAs.
	Fingerprint string
	// UserAgent is sent with every request.
	UserAgent string
}

// Client sends requests to one server. It's safe for concurrent use.
type Client struct {
	baseURL string
	auth    string
	// tokenID is the API token's ID, user@realm!name.
	tokenID   string
	userAgent string
	http      *http.Client

	// datastoreWrites makes the client write one datastore at a time. PBS holds the lock of
	// the datastores' configuration while a task creates a datastore, which can take minutes
	// on slow disks, and other writes wait only 10 seconds for it.
	datastoreWrites sync.Mutex
}

// requestTimeout bounds a single request. Long operations run as tasks, which are polled
// with separate requests.
const requestTimeout = time.Minute

// maxResponseSize bounds how much of a response is read.
const maxResponseSize = 16 << 20

// New checks cfg and returns a client. It doesn't contact the server.
func New(cfg Config) (*Client, error) {
	baseURL, err := parseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	if err := checkAPIToken(cfg.APIToken); err != nil {
		return nil, err
	}
	tlsConfig, err := newTLSConfig(cfg.Fingerprint)
	if err != nil {
		return nil, err
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig

	return &Client{
		baseURL:   baseURL,
		auth:      "PBSAPIToken=" + cfg.APIToken,
		tokenID:   strings.SplitN(cfg.APIToken, ":", 2)[0],
		userAgent: cfg.UserAgent,
		http:      &http.Client{Transport: transport, Timeout: requestTimeout},
	}, nil
}

func parseEndpoint(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("endpoint %q isn't a URL: %w", endpoint, err)
	}
	if u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("endpoint %q isn't an https:// URL with a host", endpoint)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("endpoint %q has a user, a query or a fragment", endpoint)
	}
	return strings.TrimSuffix(u.String(), "/") + "/api2/json", nil
}

// apiTokenPattern is PBS's pattern for a token ID, followed by the secret.
var apiTokenPattern = regexp.MustCompile(
	`^[^\s:/[:cntrl:]]+@[A-Za-z0-9_][A-Za-z0-9._\-]*![A-Za-z0-9_][A-Za-z0-9._\-]*:\S+$`)

// checkAPIToken checks the token's form. The error doesn't contain the token, which holds
// the secret.
func checkAPIToken(token string) error {
	if !apiTokenPattern.MatchString(token) {
		return errors.New("the API token isn't in the form user@realm!name:secret")
	}
	return nil
}

// Error is a response with a status other than 2xx.
type Error struct {
	Method     string
	Path       string
	StatusCode int
	// Message is the body of the response: PBS's own explanation.
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s %s returned HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// path joins segments into an API path, escaping each one.
func path(segments ...string) string {
	var b strings.Builder
	for _, s := range segments {
		b.WriteByte('/')
		b.WriteString(url.PathEscape(s))
	}
	return b.String()
}

// do sends a request. A non-nil body is sent as JSON. A non-nil out receives the response's
// data.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%s %s: encoding the request: %w", method, path, err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, reqBody)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.Header.Set("Authorization", c.auth)
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return fmt.Errorf("%s %s: reading the response: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &Error{Method: method, Path: path, StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(data))}
	}
	if out == nil {
		return nil
	}

	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("%s %s: decoding the response: %w", method, path, err)
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("%s %s: decoding the response's data: %w", method, path, err)
	}
	return nil
}
