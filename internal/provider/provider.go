// Package provider is the Terraform provider for Proxmox Backup Server.
package provider

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/acl"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/apitoken"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/datastore"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/namespace"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/prunejob"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/remote"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/syncjob"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/user"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/verifyjob"
)

// supportedMajor is the major version of PBS that the provider supports.
const supportedMajor = "4"

// Environment variables that the provider reads when an attribute isn't set.
const (
	envEndpoint    = "PBS_ENDPOINT"
	envAPIToken    = "PBS_API_TOKEN" //nolint:gosec // the variable's name, not a credential
	envFingerprint = "PBS_FINGERPRINT"
)

var _ provider.Provider = (*pbsProvider)(nil)

type pbsProvider struct {
	version string
}

// New returns a function that creates the provider, as providerserver expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &pbsProvider{version: version}
	}
}

type providerModel struct {
	Endpoint    types.String `tfsdk:"endpoint"`
	APIToken    types.String `tfsdk:"api_token"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

func (p *pbsProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "pbs"
	resp.Version = p.version
}

func (p *pbsProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the configuration of a Proxmox Backup Server through its REST API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "The server's URL, such as `https://pbs.example.com:8007`. " +
					"Defaults to the environment variable `" + envEndpoint + "`.",
				Optional: true,
			},
			"api_token": schema.StringAttribute{
				MarkdownDescription: "An API token and its secret: `user@realm!name:secret`. " +
					"Defaults to the environment variable `" + envAPIToken + "`.",
				Optional:  true,
				Sensitive: true,
			},
			"fingerprint": schema.StringAttribute{
				MarkdownDescription: "The SHA-256 fingerprint of the server's certificate, as PBS shows it " +
					"(`aa:bb:...`). When it's set, the certificate is checked against it instead of the " +
					"system's CAs. Defaults to the environment variable `" + envFingerprint + "`.",
				Optional: true,
			},
		},
	}
}

func (p *pbsProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := setting(resp, m.Endpoint, "endpoint", envEndpoint)
	apiToken := setting(resp, m.APIToken, "api_token", envAPIToken)
	fingerprint := setting(resp, m.Fingerprint, "fingerprint", envFingerprint)
	if resp.Diagnostics.HasError() {
		return
	}
	if endpoint == "" {
		resp.Diagnostics.AddAttributeError(path.Root("endpoint"), "Missing PBS endpoint",
			"Set endpoint or the environment variable "+envEndpoint+".")
	}
	if apiToken == "" {
		resp.Diagnostics.AddAttributeError(path.Root("api_token"), "Missing PBS API token",
			"Set api_token or the environment variable "+envAPIToken+".")
	}
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := pbs.New(pbs.Config{
		Endpoint:    endpoint,
		APIToken:    apiToken,
		Fingerprint: fingerprint,
		UserAgent:   "terraform-provider-pbs/" + p.version,
	})
	if err != nil {
		resp.Diagnostics.AddError("Invalid provider configuration", err.Error())
		return
	}

	v, err := client.Version(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to connect to PBS", err.Error())
		return
	}
	if major, _, _ := strings.Cut(v.Version, "."); major != supportedMajor {
		resp.Diagnostics.AddError("Unsupported PBS version",
			fmt.Sprintf("The provider supports PBS %s. The server runs PBS %s.", supportedMajor, v.Version))
		return
	}

	resp.ResourceData = client
	resp.DataSourceData = client
}

// setting returns an attribute's value, or the environment variable's when the attribute
// isn't set. An unknown value is an error: the provider can't connect without it.
func setting(resp *provider.ConfigureResponse, v types.String, attribute, env string) string {
	if v.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root(attribute), "Unknown value for "+attribute,
			"The provider can't connect to PBS until "+attribute+" is known. Set it to a value that's "+
				"known at plan time, or use the environment variable "+env+".")
		return ""
	}
	if v.IsNull() {
		return os.Getenv(env)
	}
	return v.ValueString()
}

func (p *pbsProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		acl.New,
		apitoken.New,
		datastore.New,
		namespace.New,
		prunejob.New,
		verifyjob.New,
		remote.New,
		syncjob.New,
		user.New,
	}
}

func (p *pbsProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}
