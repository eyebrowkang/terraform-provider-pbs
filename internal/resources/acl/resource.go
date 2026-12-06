// Package acl is the pbs_acl resource.
package acl

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
)

var (
	_ resource.ResourceWithConfigure   = (*acl)(nil)
	_ resource.ResourceWithImportState = (*acl)(nil)
)

// PBS's pattern for ACL paths, and its roles.
var (
	pathPattern = regexp.MustCompile(`^(?:/|(?:/(?:[A-Za-z0-9_][A-Za-z0-9._\-]*))+)$`)
	roles       = []string{
		"Admin", "Audit", "NoAccess", "DatastoreAdmin", "DatastoreReader", "DatastoreBackup",
		"DatastorePowerUser", "DatastoreAudit", "RemoteAudit", "RemoteAdmin", "RemoteSyncOperator",
		"RemoteSyncPushOperator", "RemoteDatastorePowerUser", "RemoteDatastoreAdmin", "TapeAudit",
		"TapeAdmin", "TapeOperator", "TapeReader",
	}
)

// New returns the resource.
func New() resource.Resource {
	return &acl{}
}

type acl struct {
	client *pbs.Client
}

type model struct {
	Path      types.String `tfsdk:"path"`
	AuthID    types.String `tfsdk:"auth_id"`
	Role      types.String `tfsdk:"role"`
	Propagate types.Bool   `tfsdk:"propagate"`
}

func (m model) toAPI() pbs.ACLEntry {
	return pbs.ACLEntry{
		Path:      m.Path.ValueString(),
		AuthID:    m.AuthID.ValueString(),
		Role:      m.Role.ValueString(),
		Propagate: m.Propagate.ValueBool(),
	}
}

func fromAPI(e pbs.ACLEntry) model {
	return model{
		Path:      types.StringValue(e.Path),
		AuthID:    types.StringValue(e.AuthID),
		Role:      types.StringValue(e.Role),
		Propagate: types.BoolValue(e.Propagate),
	}
}

func (r *acl) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_acl"
}

func (r *acl) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An entry of the access control list: a role for a user or an API token on a path. " +
			"Path, auth ID and role identify it, so changing one replaces it. PBS deletes a token's entries " +
			"with the token, and a datastore's when the datastore is deleted without keeping its jobs, which " +
			"the provider never does.\n\n" +
			"Managing it needs `Permissions.Modify` and `Sys.Audit` on `/access/acl`: without `Sys.Audit`, PBS " +
			"shows an API token no entries. The role `Admin` has both.",
		Attributes: map[string]schema.Attribute{
			"path": schema.StringAttribute{
				MarkdownDescription: "The path, such as `/datastore/main` or `/datastore/main/site` for a " +
					"namespace. PBS doesn't check that the datastore or the namespace exists.",
				Required:      true,
				PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 128),
					stringvalidator.RegexMatches(pathPattern, ""),
				},
			},
			"auth_id": schema.StringAttribute{
				MarkdownDescription: "The user or API token, such as `pve@pbs` or `pve@pbs!backup`. It must exist.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          attr.AuthIDValidators(),
			},
			"role": schema.StringAttribute{
				MarkdownDescription: "The role, such as `DatastoreBackup`.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          []validator.String{stringvalidator.OneOf(roles...)},
			},
			"propagate": attr.Bool("Whether the role also applies below the path.", true),
		},
	}
}

func (r *acl) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

// write sets the plan's entry, then reads it back into the state.
func (r *acl) write(ctx context.Context, plan tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics, action string) {
	var m model
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	e := m.toAPI()
	if err := r.client.SetACLEntry(ctx, e); err != nil {
		diags.AddError("Unable to "+action+" ACL entry", err.Error())
		return
	}
	got, err := r.client.GetACLEntry(ctx, e.Path, e.AuthID, e.Role)
	if err != nil {
		diags.AddError("Unable to read ACL entry after setting it", err.Error())
		return
	}
	diags.Append(state.Set(ctx, fromAPI(got))...)
}

func (r *acl) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, req.Plan, &resp.State, &resp.Diagnostics, "create")
}

func (r *acl) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, err := r.client.GetACLEntry(ctx, state.Path.ValueString(), state.AuthID.ValueString(), state.Role.ValueString())
	if errors.Is(err, pbs.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read ACL entry", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, fromAPI(got))...)
}

// Update sets whether the entry propagates, the only attribute that doesn't replace it.
func (r *acl) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, req.Plan, &resp.State, &resp.Diagnostics, "update")
}

func (r *acl) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteACLEntry(ctx, state.Path.ValueString(), state.AuthID.ValueString(), state.Role.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to delete ACL entry", err.Error())
	}
}

// ImportState takes path, auth ID and role joined with ":", which none of them can contain,
// such as "/datastore/main:pve@pbs!backup:DatastoreBackup".
func (r *acl) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf(
			"The import ID is path, auth ID and role joined with \":\", such as "+
				"/datastore/main:pve@pbs!backup:DatastoreBackup, not %q.", req.ID))
		return
	}
	for i, name := range []string{"path", "auth_id", "role"} {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(name), parts[i])...)
	}
}
