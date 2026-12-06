// Package apitoken is the pbs_api_token resource.
package apitoken

import (
	"context"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
)

var (
	_ resource.ResourceWithConfigure   = (*apiToken)(nil)
	_ resource.ResourceWithImportState = (*apiToken)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &apiToken{}
}

type apiToken struct {
	client *pbs.Client
}

type model struct {
	TokenID       types.String `tfsdk:"tokenid"`
	Comment       types.String `tfsdk:"comment"`
	Enable        types.Bool   `tfsdk:"enable"`
	Expire        types.Int64  `tfsdk:"expire"`
	Secret        types.String `tfsdk:"secret"`
	SecretVersion types.Int64  `tfsdk:"secret_version"`
}

// split returns the token's user and name: "pve@pbs!backup" is "pve@pbs" and "backup". A
// user's name may contain "!", the realm and the token's name can't.
func (m model) split() (userid, name string) {
	id := m.TokenID.ValueString()
	i := strings.LastIndex(id, "!")
	if i < 0 {
		return id, ""
	}
	return id[:i], id[i+1:]
}

func toAPI(m model) pbs.Token {
	return pbs.Token{
		Comment: m.Comment.ValueStringPointer(),
		Enable:  attr.BoolToAPI(m.Enable, true),
		Expire:  attr.Int64ToAPI(m.Expire, 0),
	}
}

// fromAPI returns the model of t. The ID, the secret and its version come from m: PBS
// doesn't return the secret.
func fromAPI(t pbs.Token, m model) model {
	return model{
		TokenID:       m.TokenID,
		Comment:       types.StringPointerValue(t.Comment),
		Enable:        attr.BoolFromAPI(t.Enable, true),
		Expire:        attr.Int64FromAPI(t.Expire, 0),
		Secret:        m.Secret,
		SecretVersion: m.SecretVersion,
	}
}

func (r *apiToken) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_token"
}

func (r *apiToken) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An API token of a user. PBS generates its secret when it creates the token and " +
			"returns it only then, so the secret is in the state, which has to be stored encrypted. Changing " +
			"`secret_version` gives the token a new secret; replacing the token instead would lose its ACL " +
			"entries, which PBS deletes with the token. Deleting the user deletes its tokens.\n\n" +
			"Managing it needs `Permissions.Modify` on `/access/users`, and giving a new secret to another " +
			"user's token also on `/access/acl`. The role `Admin` has them.",
		Attributes: map[string]schema.Attribute{
			"tokenid": schema.StringAttribute{
				MarkdownDescription: "The token's ID, `user@realm!name`, such as `pve@pbs!backup`. Changing it " +
					"replaces the resource. PBS doesn't check that the user exists: refer to a `pbs_user`, such as " +
					"`\"${pbs_user.pve.userid}!backup\"`, so that Terraform creates the user first.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    attr.TokenIDValidators(),
			},
			"comment": attr.Comment(),
			"enable":  attr.Bool("Whether the token can be used. A token of a disabled user can't.", true),
			"expire":  attr.Expire("When the token expires."),
			"secret": schema.StringAttribute{
				MarkdownDescription: "The token's secret, which PBS generated. An imported token has none until " +
					"`secret_version` is set.",
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: []planmodifier.String{keepSecret{}},
			},
			"secret_version": schema.Int64Attribute{
				MarkdownDescription: "Change it to give the token a new secret. Setting it on an imported token " +
					"gives the token a new secret, which is then in the state.",
				Optional: true,
			},
		},
	}
}

// keepSecret keeps the secret in the plan, unless secret_version changes: PBS then generates
// a new one, which is only known after the apply.
type keepSecret struct{}

func (keepSecret) Description(context.Context) string {
	return "The secret stays unless secret_version changes."
}

func (m keepSecret) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (keepSecret) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var planVersion, stateVersion types.Int64
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("secret_version"), &planVersion)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("secret_version"), &stateVersion)...)
	if planVersion.Equal(stateVersion) {
		resp.PlanValue = req.StateValue
	}
}

func (r *apiToken) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

// readBack reads the token of m into the state after a write. If that fails, the state has m:
// its secret may be new, and PBS doesn't return it again.
func (r *apiToken) readBack(ctx context.Context, m model, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	diags.Append(state.Set(ctx, m)...)
	userid, name := m.split()
	t, err := r.client.Tokens(userid).Get(ctx, name)
	if err != nil {
		diags.AddError(summary, err.Error())
		return
	}
	diags.Append(state.Set(ctx, fromAPI(t, m))...)
}

func (r *apiToken) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	userid, name := plan.split()
	secret, err := r.client.CreateToken(ctx, userid, name, toAPI(plan))
	if err != nil {
		resp.Diagnostics.AddError("Unable to create API token", err.Error())
		return
	}
	plan.Secret = types.StringValue(secret)
	r.readBack(ctx, plan, &resp.State, &resp.Diagnostics, "Unable to read API token after creating it")
}

func (r *apiToken) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	userid, name := state.split()
	t, err := r.client.Tokens(userid).Get(ctx, name)
	if errors.Is(err, pbs.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read API token", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, fromAPI(t, state))...)
}

func (r *apiToken) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	userid, name := plan.split()
	if err := r.client.Tokens(userid).Update(ctx, name, toAPI(plan)); err != nil {
		resp.Diagnostics.AddError("Unable to update API token", err.Error())
		return
	}
	plan.Secret = state.Secret
	if !plan.SecretVersion.Equal(state.SecretVersion) {
		secret, err := r.client.RegenerateToken(ctx, userid, name)
		if err != nil {
			resp.Diagnostics.AddError("Unable to give the API token a new secret", err.Error())
			return
		}
		plan.Secret = types.StringValue(secret)
	}
	r.readBack(ctx, plan, &resp.State, &resp.Diagnostics, "Unable to read API token after updating it")
}

func (r *apiToken) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	userid, name := state.split()
	if err := r.client.Tokens(userid).Delete(ctx, name); err != nil {
		resp.Diagnostics.AddError("Unable to delete API token", err.Error())
	}
}

func (r *apiToken) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("tokenid"), req, resp)
}
