package apitoken

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

// A new secret is in the state even if reading the token back fails: PBS doesn't return it
// again.
func TestNewSecretStaysWhenReadBackFails(t *testing.T) {
	// The server creates tokens and gives them new secrets, but fails to return them.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var data string
		switch {
		case r.Method == http.MethodPost:
			data = `{"tokenid": "u@pbs!t", "value": "created"}`
		case r.Method == http.MethodPut && strings.Contains(string(body), "regenerate"):
			data = `{"tokenid": "u@pbs!t", "secret": "regenerated"}`
		case r.Method == http.MethodPut:
			data = `null`
		default:
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"data": `+data+`}`)
	}))
	defer srv.Close()
	fp := sha256.Sum256(srv.Certificate().Raw)
	parts := make([]string, len(fp))
	for i, b := range fp {
		parts[i] = fmt.Sprintf("%02x", b)
	}
	client, err := pbs.New(pbs.Config{Endpoint: srv.URL, APIToken: "root@pam!test:x", Fingerprint: strings.Join(parts, ":")})
	if err != nil {
		t.Fatal(err)
	}
	r := &apiToken{client: client}

	ctx := context.Background()
	var s resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &s)
	state := func(m *model) tfsdk.State {
		st := tfsdk.State{Schema: s.Schema, Raw: tftypes.NewValue(s.Schema.Type().TerraformType(ctx), nil)}
		if m != nil {
			if diags := st.Set(ctx, m); diags.HasError() {
				t.Fatal(diags)
			}
		}
		return st
	}
	plan := func(m model) tfsdk.Plan {
		st := state(&m)
		return tfsdk.Plan(st)
	}
	token := func(secret types.String, version types.Int64) model {
		return model{
			TokenID:       types.StringValue("u@pbs!t"),
			Comment:       types.StringNull(),
			Enable:        types.BoolValue(true),
			Expire:        types.Int64Value(0),
			Secret:        secret,
			SecretVersion: version,
		}
	}

	t.Run("create", func(t *testing.T) {
		resp := resource.CreateResponse{State: state(nil)}
		r.Create(ctx, resource.CreateRequest{Plan: plan(token(types.StringUnknown(), types.Int64Null()))}, &resp)
		checkSecret(t, resp.State, resp.Diagnostics.HasError(), "created")
	})
	t.Run("update", func(t *testing.T) {
		resp := resource.UpdateResponse{State: state(nil)}
		r.Update(ctx, resource.UpdateRequest{
			Plan:  plan(token(types.StringUnknown(), types.Int64Value(1))),
			State: state(new(token(types.StringValue("old"), types.Int64Null()))),
		}, &resp)
		checkSecret(t, resp.State, resp.Diagnostics.HasError(), "regenerated")
	})
}

func checkSecret(t *testing.T, state tfsdk.State, failed bool, want string) {
	t.Helper()
	if !failed {
		t.Error("no error, want one about the read-back")
	}
	if state.Raw.IsNull() {
		t.Fatalf("no state, want the secret %q in it", want)
	}
	var got model
	if diags := state.Get(context.Background(), &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.Secret.ValueString() != want {
		t.Errorf("secret in the state = %s, want %q", got.Secret, want)
	}
}
