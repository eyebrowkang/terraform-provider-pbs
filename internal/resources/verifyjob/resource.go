// Package verifyjob is the pbs_verify_job resource.
package verifyjob

import (
	"context"
	"fmt"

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
	_ resource.ResourceWithConfigure   = (*verifyJob)(nil)
	_ resource.ResourceWithImportState = (*verifyJob)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &verifyJob{}
}

type verifyJob struct {
	client *pbs.Client
}

type model struct {
	ID             types.String `tfsdk:"id"`
	Store          types.String `tfsdk:"store"`
	Schedule       types.String `tfsdk:"schedule"`
	Comment        types.String `tfsdk:"comment"`
	IgnoreVerified types.Bool   `tfsdk:"ignore_verified"`
	OutdatedAfter  types.Int64  `tfsdk:"outdated_after"`
	NS             types.String `tfsdk:"ns"`
	MaxDepth       types.Int64  `tfsdk:"max_depth"`
	ReadThreads    types.Int64  `tfsdk:"read_threads"`
	VerifyThreads  types.Int64  `tfsdk:"verify_threads"`
}

var object = crud.Object[model, pbs.VerifyJob]{
	Kind:    "verify job",
	Section: (*pbs.Client).VerifyJobs,
	ID:      func(m model) string { return m.ID.ValueString() },
	ToAPI: func(m model) pbs.VerifyJob {
		return pbs.VerifyJob{
			ID:             m.ID.ValueString(),
			Store:          m.Store.ValueString(),
			Schedule:       m.Schedule.ValueStringPointer(),
			Comment:        m.Comment.ValueStringPointer(),
			IgnoreVerified: attr.BoolToAPI(m.IgnoreVerified, true),
			OutdatedAfter:  m.OutdatedAfter.ValueInt64Pointer(),
			NS:             m.NS.ValueStringPointer(),
			MaxDepth:       m.MaxDepth.ValueInt64Pointer(),
			ReadThreads:    m.ReadThreads.ValueInt64Pointer(),
			VerifyThreads:  m.VerifyThreads.ValueInt64Pointer(),
		}
	},
	FromAPI: func(j pbs.VerifyJob) model {
		return model{
			ID:             types.StringValue(j.ID),
			Store:          types.StringValue(j.Store),
			Schedule:       types.StringPointerValue(j.Schedule),
			Comment:        types.StringPointerValue(j.Comment),
			IgnoreVerified: attr.BoolFromAPI(j.IgnoreVerified, true),
			OutdatedAfter:  types.Int64PointerValue(j.OutdatedAfter),
			NS:             types.StringPointerValue(j.NS),
			MaxDepth:       types.Int64PointerValue(j.MaxDepth),
			ReadThreads:    types.Int64PointerValue(j.ReadThreads),
			VerifyThreads:  types.Int64PointerValue(j.VerifyThreads),
		}
	},
}

func (r *verifyJob) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_verify_job"
}

func threads(description string, def int) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: fmt.Sprintf("%s Defaults to `%d`.", description, def),
		Optional:            true,
		Validators:          []validator.Int64{int64validator.Between(1, 32)},
	}
}

func (r *verifyJob) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A verify job: checks the backups of a datastore against their checksums.\n\n" +
			"Managing it needs `Datastore.Audit` and `Datastore.Verify` on `/datastore/{store}`, which the " +
			"roles `DatastoreAdmin` and `DatastoreReader` have.",
		Attributes: map[string]schema.Attribute{
			"id":    attr.ID("The job's ID."),
			"store": attr.Store("The datastore whose backups the job verifies."),
			"schedule": schema.StringAttribute{
				MarkdownDescription: "When the job runs, as a calendar event such as `daily` or `sat 05:00`. " +
					"Without a schedule the job only runs when started by hand.",
				Optional: true,
			},
			"comment": attr.Comment(),
			"ignore_verified": attr.Bool("Whether to skip backups that were verified before and whose "+
				"verification isn't outdated.", true),
			"outdated_after": schema.Int64Attribute{
				MarkdownDescription: "The number of days after which a verification is outdated. Defaults to " +
					"never. PBS deprecates `0`.",
				Optional:   true,
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"ns": attr.Namespace("The namespace to verify, such as `a/b`."),
			"max_depth": attr.MaxDepth("How many levels of namespaces below `ns` to verify: `0` verifies only " +
				"`ns`. Defaults to `7`, all of them."),
			"read_threads":   threads("The number of threads that read chunks.", 1),
			"verify_threads": threads("The number of threads that verify chunks.", 4),
		},
	}
}

func (r *verifyJob) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *verifyJob) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	object.Create(ctx, r.client, req, resp)
}

func (r *verifyJob) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *verifyJob) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	object.Update(ctx, r.client, req, resp)
}

func (r *verifyJob) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	object.Delete(ctx, r.client, req, resp)
}

func (r *verifyJob) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
