// Package prunejob is the pbs_prune_job resource.
package prunejob

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/crud"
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

var object = crud.Object[model, pbs.PruneJob]{
	Kind:    "prune job",
	Section: (*pbs.Client).PruneJobs,
	ID:      func(m model) string { return m.ID.ValueString() },
	ToAPI: func(m model) pbs.PruneJob {
		return pbs.PruneJob{
			ID:          m.ID.ValueString(),
			Store:       m.Store.ValueString(),
			Schedule:    m.Schedule.ValueString(),
			Comment:     m.Comment.ValueStringPointer(),
			Disable:     attr.BoolToAPI(m.Disable, false),
			NS:          m.NS.ValueStringPointer(),
			MaxDepth:    m.MaxDepth.ValueInt64Pointer(),
			KeepLast:    m.KeepLast.ValueInt64Pointer(),
			KeepHourly:  m.KeepHourly.ValueInt64Pointer(),
			KeepDaily:   m.KeepDaily.ValueInt64Pointer(),
			KeepWeekly:  m.KeepWeekly.ValueInt64Pointer(),
			KeepMonthly: m.KeepMonthly.ValueInt64Pointer(),
			KeepYearly:  m.KeepYearly.ValueInt64Pointer(),
		}
	},
	FromAPI: func(j pbs.PruneJob) model {
		return model{
			ID:          types.StringValue(j.ID),
			Store:       types.StringValue(j.Store),
			Schedule:    types.StringValue(j.Schedule),
			Comment:     types.StringPointerValue(j.Comment),
			Disable:     attr.BoolFromAPI(j.Disable, false),
			NS:          types.StringPointerValue(j.NS),
			MaxDepth:    types.Int64PointerValue(j.MaxDepth),
			KeepLast:    types.Int64PointerValue(j.KeepLast),
			KeepHourly:  types.Int64PointerValue(j.KeepHourly),
			KeepDaily:   types.Int64PointerValue(j.KeepDaily),
			KeepWeekly:  types.Int64PointerValue(j.KeepWeekly),
			KeepMonthly: types.Int64PointerValue(j.KeepMonthly),
			KeepYearly:  types.Int64PointerValue(j.KeepYearly),
		}
	},
}

func (r *pruneJob) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_prune_job"
}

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
			"id":    attr.ID("The job's ID."),
			"store": attr.Store("The datastore whose backups the job prunes."),
			"schedule": schema.StringAttribute{
				MarkdownDescription: "When the job runs, as a calendar event such as `daily` or `sat 05:00`.",
				Required:            true,
			},
			"comment": attr.Comment(),
			"disable": attr.Bool("Whether the job is disabled.", false),
			"ns":      attr.Namespace("The namespace to prune, such as `a/b`."),
			"max_depth": attr.MaxDepth("How many levels of namespaces below `ns` to prune: `0` prunes only " +
				"`ns`. Defaults to all of them."),
			"keep_last":    keep("The number of the newest backups to keep."),
			"keep_hourly":  keep("The number of hourly backups to keep."),
			"keep_daily":   keep("The number of daily backups to keep."),
			"keep_weekly":  keep("The number of weekly backups to keep."),
			"keep_monthly": keep("The number of monthly backups to keep."),
			"keep_yearly":  keep("The number of yearly backups to keep."),
		},
	}
}

func (r *pruneJob) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *pruneJob) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	object.Create(ctx, r.client, req, resp)
}

func (r *pruneJob) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *pruneJob) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	object.Update(ctx, r.client, req, resp)
}

func (r *pruneJob) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	object.Delete(ctx, r.client, req, resp)
}

func (r *pruneJob) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
