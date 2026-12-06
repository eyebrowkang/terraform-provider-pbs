// Package datastore is the pbs_datastore resource.
package datastore

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/crud"
)

var (
	_ resource.ResourceWithConfigure   = (*datastore)(nil)
	_ resource.ResourceWithImportState = (*datastore)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &datastore{}
}

type datastore struct {
	client *pbs.Client
}

type model struct {
	Name           types.String `tfsdk:"name"`
	Path           types.String `tfsdk:"path"`
	Comment        types.String `tfsdk:"comment"`
	GCSchedule     types.String `tfsdk:"gc_schedule"`
	VerifyNew      types.Bool   `tfsdk:"verify_new"`
	ReuseDatastore types.Bool   `tfsdk:"reuse_datastore"`
}

// object reads and updates datastores. The resource creates and deletes them itself: both
// run as tasks.
var object = crud.Object[model, pbs.Datastore]{
	Kind:    "datastore",
	Section: (*pbs.Client).Datastores,
	ID:      func(m model) string { return m.Name.ValueString() },
	ToAPI: func(m model) pbs.Datastore {
		return pbs.Datastore{
			Name:       m.Name.ValueString(),
			Path:       m.Path.ValueString(),
			Comment:    m.Comment.ValueStringPointer(),
			GCSchedule: m.GCSchedule.ValueStringPointer(),
			VerifyNew:  attr.BoolToAPI(m.VerifyNew, false),
		}
	},
	FromAPI: func(d pbs.Datastore) model {
		return model{
			Name:           types.StringValue(d.Name),
			Path:           types.StringValue(d.Path),
			Comment:        types.StringPointerValue(d.Comment),
			GCSchedule:     types.StringPointerValue(d.GCSchedule),
			VerifyNew:      attr.BoolFromAPI(d.VerifyNew, false),
			ReuseDatastore: types.BoolValue(false),
		}
	},
	// reuse_datastore only matters on create, and PBS doesn't keep it. An imported datastore
	// has none: false.
	Keep: func(to *model, from model) {
		if !from.ReuseDatastore.IsNull() {
			to.ReuseDatastore = from.ReuseDatastore
		}
	},
}

func (r *datastore) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_datastore"
}

func (r *datastore) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A datastore's configuration. Destroying it removes the configuration and keeps " +
			"the data on disk, and the jobs and ACL entries that refer to it, which are resources of their " +
			"own. A new datastore with `reuse_datastore` takes the data back.\n\n" +
			"Creating and destroying it needs `Datastore.Allocate` on `/datastore`, which only the role " +
			"`Admin` has. Updating it needs `Datastore.Modify` on `/datastore/{name}` (role " +
			"`DatastoreAdmin`), and reading it `Datastore.Audit` there.",
		Attributes: map[string]schema.Attribute{
			"name": attr.ID("The datastore's name."),
			"path": schema.StringAttribute{
				MarkdownDescription: "The absolute path of the datastore's directory. PBS creates it if it doesn't " +
					"exist; it must be empty unless `reuse_datastore` is set. Changing it replaces the resource.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.LengthBetween(1, 4096)},
			},
			"comment": attr.MultiLineComment(),
			"gc_schedule": schema.StringAttribute{
				MarkdownDescription: "When garbage collection runs, as a calendar event such as `daily` or " +
					"`sat 05:00`. Without it, garbage collection only runs when started.",
				Optional: true,
			},
			"verify_new":      attr.Bool("Whether PBS verifies each backup right after it finishes.", false),
			"reuse_datastore": reuseDatastore(),
		},
	}
}

// reuseDatastore only matters when the datastore is created. Removing it from the
// configuration afterwards keeps the state's value, so the plan has no change.
func reuseDatastore() schema.BoolAttribute {
	a := attr.Bool("Whether to create the datastore in a directory that holds a datastore already, such "+
		"as one whose configuration was destroyed, taking over its data. It only matters when the datastore "+
		"is created: removing it afterwards changes nothing.", false)
	a.PlanModifiers = []planmodifier.Bool{keepWhenUnset{}}
	return a
}

// keepWhenUnset plans the state's value when the configuration doesn't set the attribute.
type keepWhenUnset struct{}

func (keepWhenUnset) Description(context.Context) string {
	return "Keeps the state's value when the configuration doesn't set it."
}

func (m keepWhenUnset) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (keepWhenUnset) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.ConfigValue.IsNull() && !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
	}
}

func (r *datastore) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *datastore) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.CreateDatastore(ctx, object.ToAPI(plan), plan.ReuseDatastore.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Unable to create datastore", err.Error())
		return
	}
	object.ReadBack(ctx, r.client, plan, &resp.State, &resp.Diagnostics, "Unable to read datastore after creating it")
}

func (r *datastore) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *datastore) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	object.Update(ctx, r.client, req, resp)
}

func (r *datastore) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteDatastore(ctx, state.Name.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to delete datastore", err.Error())
	}
}

func (r *datastore) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}
