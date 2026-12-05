package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const testToken = "root@pam!test:c2b1d3a8-7c1e-4a43-9a43-3c5d6b1f0e21"

func TestSchemaIsValid(t *testing.T) {
	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		t.Errorf("%s: %s", d.Summary, d.Detail)
	}
}

// fakePBS starts a server that answers /version with the given version, and returns its
// URL and certificate fingerprint.
func fakePBS(t *testing.T, version string) (endpoint, fingerprint string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/version" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"version":"`+version+`","release":"1","repoid":"x"}}`)
	}))
	t.Cleanup(srv.Close)

	sum := sha256.Sum256(srv.Certificate().Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = hex.EncodeToString([]byte{b})
	}
	return srv.URL, strings.Join(parts, ":")
}

// configure runs Configure with the given attributes; the others are null. The PBS_*
// environment variables are cleared unless the test sets them afterwards.
func configure(t *testing.T, attrs map[string]tftypes.Value) provider.ConfigureResponse {
	t.Helper()
	ctx := context.Background()
	p := New("test")()

	var schemaResp provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &schemaResp)

	values := map[string]tftypes.Value{}
	for name := range schemaResp.Schema.Attributes {
		values[name] = tftypes.NewValue(tftypes.String, nil)
	}
	for name, v := range attrs {
		values[name] = v
	}
	config := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), values),
	}

	var resp provider.ConfigureResponse
	p.Configure(ctx, provider.ConfigureRequest{Config: config}, &resp)
	return resp
}

func str(s string) tftypes.Value {
	return tftypes.NewValue(tftypes.String, s)
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, env := range []string{envEndpoint, envAPIToken, envFingerprint} {
		t.Setenv(env, "")
	}
}

func wantError(t *testing.T, resp provider.ConfigureResponse, summary string) {
	t.Helper()
	for _, d := range resp.Diagnostics.Errors() {
		if d.Summary() == summary {
			return
		}
	}
	t.Errorf("diagnostics = %v, want an error %q", resp.Diagnostics, summary)
}

func wantClient(t *testing.T, resp provider.ConfigureResponse) {
	t.Helper()
	if resp.Diagnostics.HasError() {
		t.Fatalf("diagnostics = %v", resp.Diagnostics)
	}
	if _, ok := resp.ResourceData.(*pbs.Client); !ok {
		t.Errorf("ResourceData = %T, want *pbs.Client", resp.ResourceData)
	}
}

func TestConfigureFromAttributes(t *testing.T) {
	clearEnv(t)
	endpoint, fingerprint := fakePBS(t, "4.2")
	wantClient(t, configure(t, map[string]tftypes.Value{
		"endpoint": str(endpoint), "api_token": str(testToken), "fingerprint": str(fingerprint),
	}))
}

func TestConfigureFromEnvironment(t *testing.T) {
	endpoint, fingerprint := fakePBS(t, "4.2")
	t.Setenv(envEndpoint, endpoint)
	t.Setenv(envAPIToken, testToken)
	t.Setenv(envFingerprint, fingerprint)
	wantClient(t, configure(t, nil))
}

func TestAttributesOverrideEnvironment(t *testing.T) {
	endpoint, fingerprint := fakePBS(t, "4.2")
	t.Setenv(envEndpoint, "https://wrong.invalid:8007")
	t.Setenv(envAPIToken, "wrong")
	t.Setenv(envFingerprint, "wrong")
	wantClient(t, configure(t, map[string]tftypes.Value{
		"endpoint": str(endpoint), "api_token": str(testToken), "fingerprint": str(fingerprint),
	}))
}

func TestConfigureMissingSettings(t *testing.T) {
	clearEnv(t)
	resp := configure(t, nil)
	wantError(t, resp, "Missing PBS endpoint")
	wantError(t, resp, "Missing PBS API token")
}

func TestConfigureUnknownSetting(t *testing.T) {
	clearEnv(t)
	resp := configure(t, map[string]tftypes.Value{
		"endpoint":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"api_token": str(testToken),
	})
	wantError(t, resp, "Unknown value for endpoint")
}

func TestConfigureInvalidSetting(t *testing.T) {
	clearEnv(t)
	resp := configure(t, map[string]tftypes.Value{
		"endpoint": str("https://pbs.example.com:8007"), "api_token": str("root@pam!test"),
	})
	wantError(t, resp, "Invalid provider configuration")
}

func TestConfigureUnsupportedVersion(t *testing.T) {
	clearEnv(t)
	endpoint, fingerprint := fakePBS(t, "3.4")
	resp := configure(t, map[string]tftypes.Value{
		"endpoint": str(endpoint), "api_token": str(testToken), "fingerprint": str(fingerprint),
	})
	wantError(t, resp, "Unsupported PBS version")
}
