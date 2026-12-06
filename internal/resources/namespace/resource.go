// Package namespace is the pbs_namespace resource.
package namespace

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
)

var (
	_ resource.ResourceWithConfigure   = (*namespace)(nil)
	_ resource.ResourceWithImportState = (*namespace)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &namespace{}
}

type namespace struct {
	client *pbs.Client
}

type model struct {
	Store types.String `tfsdk:"store"`
	NS    types.String `tfsdk:"ns"`
}

func (r *namespace) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_namespace"
}

func (r *namespace) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A namespace in a datastore. PBS can't change a namespace, so changing an " +
			"attribute replaces it.\n\n" +
			"Destroying it never deletes backups: PBS refuses to delete a namespace that holds backups, and " +
			"the provider refuses to delete one with child namespaces, which PBS would delete with it.\n\n" +
			"Managing it needs `Datastore.Modify` on the parent namespace, `/datastore/{store}` or " +
			"`/datastore/{store}/{parent}`. Destroying it also needs `Datastore.Audit`, `Datastore.Modify` or " +
			"`Datastore.Backup` on the namespace, propagated, with no ACL entry for the API token or its user " +
			"below the namespace, and `Sys.Audit` on `/access/acl` to check that: PBS lists only the " +
			"namespaces that the API token may see, but deletes the empty ones below a namespace whether it may " +
			"see them or not. The role `DatastoreAdmin` on the datastore, propagated, and the role `Audit` on " +
			"`/access/acl` have all of them.",
		Attributes: map[string]schema.Attribute{
			"store": schema.StringAttribute{
				MarkdownDescription: "The datastore.",
				Required:            true,
				PlanModifiers:       replace,
				Validators:          attr.IDValidators(),
			},
			"ns": schema.StringAttribute{
				MarkdownDescription: "The namespace's path, such as `site` or `site/cluster`, as jobs refer to " +
					"it. Its parent must exist: use another `pbs_namespace` for it.",
				Required:      true,
				PlanModifiers: replace,
				Validators:    attr.NamespaceValidators(),
			},
		},
	}
}

func (r *namespace) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *namespace) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	store, ns := plan.Store.ValueString(), plan.NS.ValueString()
	if err := r.client.CreateNamespace(ctx, store, ns); err != nil {
		resp.Diagnostics.AddError("Unable to create namespace", err.Error())
		return
	}
	if err := r.client.GetNamespace(ctx, store, ns); err != nil {
		resp.Diagnostics.AddError("Unable to read namespace after creating it", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *namespace) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.GetNamespace(ctx, state.Store.ValueString(), state.NS.ValueString())
	if errors.Is(err, pbs.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read namespace", err.Error())
	}
}

// Update is never called: every attribute replaces the namespace.
func (r *namespace) Update(_ context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.State.Raw = req.Plan.Raw
}

func (r *namespace) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteNamespace(ctx, state.Store.ValueString(), state.NS.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to delete namespace", err.Error())
	}
}

// ImportState takes the datastore and the namespace's path, such as "main/site/cluster".
func (r *namespace) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	store, ns, ok := strings.Cut(req.ID, "/")
	if !ok || store == "" || ns == "" {
		resp.Diagnostics.AddError("Invalid import ID",
			fmt.Sprintf("The import ID is the datastore and the namespace's path, such as main/site/cluster, not %q.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("store"), store)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("ns"), ns)...)
}
