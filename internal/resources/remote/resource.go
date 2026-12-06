// Package remote is the pbs_remote resource.
package remote

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/crud"
)

var (
	_ resource.ResourceWithConfigure   = (*remote)(nil)
	_ resource.ResourceWithImportState = (*remote)(nil)
)

// PBS's patterns.
var (
	fingerprintPattern = regexp.MustCompile(`^(?:[0-9a-fA-F][0-9a-fA-F])(?::[0-9a-fA-F][0-9a-fA-F]){31}$`)
	passwordPattern    = regexp.MustCompile(`^[[:^cntrl:]]*$`)
)

// New returns the resource.
func New() resource.Resource {
	return &remote{}
}

type remote struct {
	client *pbs.Client
}

type model struct {
	Name              types.String `tfsdk:"name"`
	Host              types.String `tfsdk:"host"`
	Port              types.Int64  `tfsdk:"port"`
	AuthID            types.String `tfsdk:"auth_id"`
	PasswordWO        types.String `tfsdk:"password_wo"`
	PasswordWOVersion types.Int64  `tfsdk:"password_wo_version"`
	Fingerprint       types.String `tfsdk:"fingerprint"`
	Comment           types.String `tfsdk:"comment"`
	UseNodeProxy      types.Bool   `tfsdk:"use_node_proxy"`
}

// object reads and deletes remotes. The resource creates and updates them itself: the
// password is write-only, so it comes from the configuration, and an update only sends it
// when password_wo_version changes.
var object = crud.Object[model, pbs.Remote]{
	Kind:    "remote",
	Section: (*pbs.Client).Remotes,
	ID:      func(m model) string { return m.Name.ValueString() },
	ToAPI: func(m model) pbs.Remote {
		return pbs.Remote{
			Name:         m.Name.ValueString(),
			Host:         m.Host.ValueString(),
			Port:         m.Port.ValueInt64Pointer(),
			AuthID:       m.AuthID.ValueString(),
			Fingerprint:  m.Fingerprint.ValueStringPointer(),
			Comment:      m.Comment.ValueStringPointer(),
			UseNodeProxy: attr.BoolToAPI(m.UseNodeProxy, false),
		}
	},
	FromAPI: func(r pbs.Remote) model {
		return model{
			Name:         types.StringValue(r.Name),
			Host:         types.StringValue(r.Host),
			Port:         types.Int64PointerValue(r.Port),
			AuthID:       types.StringValue(r.AuthID),
			Fingerprint:  types.StringPointerValue(r.Fingerprint),
			Comment:      types.StringPointerValue(r.Comment),
			UseNodeProxy: attr.BoolFromAPI(r.UseNodeProxy, false),
		}
	},
	Keep: func(to *model, from model) { to.PasswordWOVersion = from.PasswordWOVersion },
}

func (r *remote) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_remote"
}

func (r *remote) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A remote: another PBS that sync jobs pull from or push to.\n\n" +
			"Managing it needs `Remote.Audit` and `Remote.Modify` on `/remote/{name}`, and creating it " +
			"`Remote.Modify` on `/remote`. The role `RemoteAdmin` on `/remote` has them.",
		Attributes: map[string]schema.Attribute{
			"name": attr.ID("The remote's name."),
			"host": schema.StringAttribute{
				MarkdownDescription: "The remote's DNS name or IP address.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(hostPattern, "")},
			},
			"port": schema.Int64Attribute{
				MarkdownDescription: "The remote's port. Defaults to `8007`.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 65535)},
			},
			"auth_id": schema.StringAttribute{
				MarkdownDescription: "The user or API token that logs in to the remote, such as `sync@pbs` or " +
					"`sync@pbs!main`.",
				Required:   true,
				Validators: attr.AuthIDValidators(),
			},
			"password_wo": schema.StringAttribute{
				MarkdownDescription: "The password of `auth_id`, or the API token's secret. It's sent to PBS " +
					"when the remote is created and when `password_wo_version` changes.",
				Required:  true,
				Sensitive: true,
				WriteOnly: true,
				Validators: []validator.String{
					attr.Secret(stringvalidator.LengthBetween(1, 1024)),
					attr.Secret(stringvalidator.RegexMatches(passwordPattern, "")),
				},
			},
			"password_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change it to send `password_wo` to PBS again, after changing the password. " +
					"An imported remote has none, so setting it sends the password.",
				Optional: true,
			},
			"fingerprint": schema.StringAttribute{
				MarkdownDescription: "The SHA-256 fingerprint of the remote's certificate, such as `AB:CD:...`. " +
					"Without it the certificate is checked against the system's CAs.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.RegexMatches(fingerprintPattern, "")},
			},
			"comment": attr.Comment(),
			"use_node_proxy": attr.Bool("Whether to connect through the HTTP proxy that the node's "+
				"configuration sets.", false),
		},
	}
}

func (r *remote) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

// password returns password_wo, which is only in the configuration.
func password(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) *string {
	var v types.String
	diags.Append(config.GetAttribute(ctx, path.Root("password_wo"), &v)...)
	return v.ValueStringPointer()
}

func (r *remote) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	v := object.ToAPI(plan)
	v.Password = password(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Remotes().Create(ctx, v); err != nil {
		resp.Diagnostics.AddError("Unable to create remote", err.Error())
		return
	}
	object.ReadBack(ctx, r.client, plan, &resp.State, &resp.Diagnostics, "Unable to read remote after creating it")
}

func (r *remote) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *remote) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	v := object.ToAPI(plan)
	if !plan.PasswordWOVersion.Equal(state.PasswordWOVersion) {
		v.Password = password(ctx, req.Config, &resp.Diagnostics)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Remotes().Update(ctx, plan.Name.ValueString(), v); err != nil {
		resp.Diagnostics.AddError("Unable to update remote", err.Error())
		return
	}
	object.ReadBack(ctx, r.client, plan, &resp.State, &resp.Diagnostics, "Unable to read remote after updating it")
}

func (r *remote) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	object.Delete(ctx, r.client, req, resp)
}

func (r *remote) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}
