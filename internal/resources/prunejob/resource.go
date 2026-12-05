// Package prunejob is the pbs_prune_job resource.
package prunejob

import (
	"context"
	"errors"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

var (
	_ resource.ResourceWithConfigure   = (*pruneJob)(nil)
	_ resource.ResourceWithImportState = (*pruneJob)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &pruneJob{}
}

type pruneJob struct {
	client *pbs.Client
}

type model struct {
	ID          types.String `tfsdk:"id"`
	Store       types.String `tfsdk:"store"`
	Schedule    types.String `tfsdk:"schedule"`
	Comment     types.String `tfsdk:"comment"`
	Disable     types.Bool   `tfsdk:"disable"`
	NS          types.String `tfsdk:"ns"`
	MaxDepth    types.Int64  `tfsdk:"max_depth"`
	KeepLast    types.Int64  `tfsdk:"keep_last"`
	KeepHourly  types.Int64  `tfsdk:"keep_hourly"`
	KeepDaily   types.Int64  `tfsdk:"keep_daily"`
	KeepWeekly  types.Int64  `tfsdk:"keep_weekly"`
	KeepMonthly types.Int64  `tfsdk:"keep_monthly"`
	KeepYearly  types.Int64  `tfsdk:"keep_yearly"`
}

func (m model) toAPI() pbs.PruneJob {
	return pbs.PruneJob{
		ID:          m.ID.ValueString(),
		Store:       m.Store.ValueString(),
		Schedule:    m.Schedule.ValueString(),
		Comment:     m.Comment.ValueStringPointer(),
		Disable:     boolToAPI(m.Disable, false),
		NS:          m.NS.ValueStringPointer(),
		MaxDepth:    m.MaxDepth.ValueInt64Pointer(),
		KeepLast:    m.KeepLast.ValueInt64Pointer(),
		KeepHourly:  m.KeepHourly.ValueInt64Pointer(),
		KeepDaily:   m.KeepDaily.ValueInt64Pointer(),
		KeepWeekly:  m.KeepWeekly.ValueInt64Pointer(),
		KeepMonthly: m.KeepMonthly.ValueInt64Pointer(),
		KeepYearly:  m.KeepYearly.ValueInt64Pointer(),
	}
}

func fromAPI(j pbs.PruneJob) model {
	return model{
		ID:          types.StringValue(j.ID),
		Store:       types.StringValue(j.Store),
		Schedule:    types.StringValue(j.Schedule),
		Comment:     types.StringPointerValue(j.Comment),
		Disable:     boolFromAPI(j.Disable, false),
		NS:          types.StringPointerValue(j.NS),
		MaxDepth:    types.Int64PointerValue(j.MaxDepth),
		KeepLast:    types.Int64PointerValue(j.KeepLast),
		KeepHourly:  types.Int64PointerValue(j.KeepHourly),
		KeepDaily:   types.Int64PointerValue(j.KeepDaily),
		KeepWeekly:  types.Int64PointerValue(j.KeepWeekly),
		KeepMonthly: types.Int64PointerValue(j.KeepMonthly),
		KeepYearly:  types.Int64PointerValue(j.KeepYearly),
	}
}

// boolToAPI writes a boolean's default by clearing the property: PBS doesn't keep it.
func boolToAPI(v types.Bool, def bool) *bool {
	if v.ValueBool() == def {
		return nil
	}
	b := v.ValueBool()
	return &b
}

// boolFromAPI reads a property that isn't set as the default.
func boolFromAPI(v *bool, def bool) types.Bool {
	if v == nil {
		return types.BoolValue(def)
	}
	return types.BoolValue(*v)
}

func (r *pruneJob) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_prune_job"
}

// PBS's patterns for IDs, comments and namespaces.
var (
	idPattern      = regexp.MustCompile(`^(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)$`)
	commentPattern = regexp.MustCompile(`^[[:^cntrl:]]*$`)
	nsPattern      = regexp.MustCompile(`^(?:(?:(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)/){0,7}(?:[A-Za-z0-9_][A-Za-z0-9._\-]*))?$`)
)

func keep(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description,
		Optional:            true,
		Validators:          []validator.Int64{int64validator.AtLeast(1)},
	}
}

func (r *pruneJob) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A prune job: removes backups of a datastore on a schedule, keeping the ones its " +
			"`keep_*` options select.\n\n" +
			"Managing it needs `Datastore.Audit`, `Datastore.Modify` and `Datastore.Verify` on " +
			"`/datastore/{store}`, which the role `DatastoreAdmin` has.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The job's ID. Changing it replaces the job.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators: []validator.String{
					stringvalidator.LengthBetween(3, 32),
					stringvalidator.RegexMatches(idPattern, ""),
				},
			},
			"store": schema.StringAttribute{
				MarkdownDescription: "The datastore whose backups the job prunes.",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(3, 32),
					stringvalidator.RegexMatches(idPattern, ""),
				},
			},
			"schedule": schema.StringAttribute{
				MarkdownDescription: "When the job runs, as a calendar event such as `daily` or `sat 05:00`.",
				Required:            true,
			},
			"comment": schema.StringAttribute{
				MarkdownDescription: "A comment.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(128),
					stringvalidator.RegexMatches(commentPattern, ""),
				},
			},
			"disable": schema.BoolAttribute{
				MarkdownDescription: "Whether the job is disabled. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"ns": schema.StringAttribute{
				MarkdownDescription: "The namespace to prune, such as `a/b`. Leave it unset for the datastore's " +
					"root namespace.",
				Optional: true,
				Validators: []validator.String{
					// Unset is the root. PBS treats an empty namespace differently on create and update.
					stringvalidator.LengthAtLeast(1),
					stringvalidator.LengthAtMost(256),
					stringvalidator.RegexMatches(nsPattern, ""),
				},
			},
			"max_depth": schema.Int64Attribute{
				MarkdownDescription: "How many levels of namespaces below `ns` to prune: `0` prunes only `ns`. " +
					"Defaults to all of them.",
				Optional:   true,
				Validators: []validator.Int64{int64validator.Between(0, 7)},
			},
			"keep_last":    keep("The number of the newest backups to keep."),
			"keep_hourly":  keep("The number of hourly backups to keep."),
			"keep_daily":   keep("The number of daily backups to keep."),
			"keep_weekly":  keep("The number of weekly backups to keep."),
			"keep_monthly": keep("The number of monthly backups to keep."),
			"keep_yearly":  keep("The number of yearly backups to keep."),
		},
	}
}

func (r *pruneJob) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*pbs.Client)
}

func (r *pruneJob) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.PruneJobs().Create(ctx, plan.toAPI()); err != nil {
		resp.Diagnostics.AddError("Unable to create prune job", err.Error())
		return
	}
	r.read(ctx, plan.ID.ValueString(), &resp.State, &resp.Diagnostics, "Unable to read prune job after creating it")
}

func (r *pruneJob) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	job, err := r.client.PruneJobs().Get(ctx, state.ID.ValueString())
	if errors.Is(err, pbs.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read prune job", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, fromAPI(job))...)
}

func (r *pruneJob) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.PruneJobs().Update(ctx, plan.ID.ValueString(), plan.toAPI()); err != nil {
		resp.Diagnostics.AddError("Unable to update prune job", err.Error())
		return
	}
	r.read(ctx, plan.ID.ValueString(), &resp.State, &resp.Diagnostics, "Unable to read prune job after updating it")
}

func (r *pruneJob) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state model
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.PruneJobs().Delete(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to delete prune job", err.Error())
	}
}

func (r *pruneJob) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// read reads the job back from PBS into the state, after a create or an update.
func (r *pruneJob) read(ctx context.Context, id string, state *tfsdk.State, diags *diag.Diagnostics, summary string) {
	job, err := r.client.PruneJobs().Get(ctx, id)
	if err != nil {
		diags.AddError(summary, err.Error())
		return
	}
	diags.Append(state.Set(ctx, fromAPI(job))...)
}
