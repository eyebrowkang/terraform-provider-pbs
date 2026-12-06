// Package syncjob is the pbs_sync_job resource.
package syncjob

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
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
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/bytesize"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/crud"
)

var (
	_ resource.ResourceWithConfigure   = (*syncJob)(nil)
	_ resource.ResourceWithImportState = (*syncJob)(nil)
)

// New returns the resource.
func New() resource.Resource {
	return &syncJob{}
}

type syncJob struct {
	client *pbs.Client
}

type model struct {
	ID             types.String   `tfsdk:"id"`
	Store          types.String   `tfsdk:"store"`
	NS             types.String   `tfsdk:"ns"`
	SyncDirection  types.String   `tfsdk:"sync_direction"`
	Remote         types.String   `tfsdk:"remote"`
	RemoteStore    types.String   `tfsdk:"remote_store"`
	RemoteNS       types.String   `tfsdk:"remote_ns"`
	Owner          types.String   `tfsdk:"owner"`
	Schedule       types.String   `tfsdk:"schedule"`
	Comment        types.String   `tfsdk:"comment"`
	MaxDepth       types.Int64    `tfsdk:"max_depth"`
	GroupFilter    []types.String `tfsdk:"group_filter"`
	TransferLast   types.Int64    `tfsdk:"transfer_last"`
	RemoveVanished types.Bool     `tfsdk:"remove_vanished"`
	EncryptedOnly  types.Bool     `tfsdk:"encrypted_only"`
	VerifiedOnly   types.Bool     `tfsdk:"verified_only"`
	ResyncCorrupt  types.Bool     `tfsdk:"resync_corrupt"`
	RunOnMount     types.Bool     `tfsdk:"run_on_mount"`
	UnmountOnDone  types.Bool     `tfsdk:"unmount_on_done"`
	RateIn         bytesize.Value `tfsdk:"rate_in"`
	BurstIn        bytesize.Value `tfsdk:"burst_in"`
	RateOut        bytesize.Value `tfsdk:"rate_out"`
	BurstOut       bytesize.Value `tfsdk:"burst_out"`
	WorkerThreads  types.Int64    `tfsdk:"worker_threads"`
}

var object = crud.Object[model, pbs.SyncJob]{
	Kind:    "sync job",
	Section: (*pbs.Client).SyncJobs,
	ID:      func(m model) string { return m.ID.ValueString() },
	ToAPI: func(m model) pbs.SyncJob {
		return pbs.SyncJob{
			ID:             m.ID.ValueString(),
			Store:          m.Store.ValueString(),
			NS:             m.NS.ValueStringPointer(),
			SyncDirection:  m.SyncDirection.ValueStringPointer(),
			Remote:         m.Remote.ValueStringPointer(),
			RemoteStore:    m.RemoteStore.ValueString(),
			RemoteNS:       m.RemoteNS.ValueStringPointer(),
			Owner:          m.Owner.ValueStringPointer(),
			Schedule:       m.Schedule.ValueStringPointer(),
			Comment:        m.Comment.ValueStringPointer(),
			MaxDepth:       m.MaxDepth.ValueInt64Pointer(),
			GroupFilter:    attr.ListToAPI(m.GroupFilter),
			TransferLast:   m.TransferLast.ValueInt64Pointer(),
			RemoveVanished: attr.BoolToAPI(m.RemoveVanished, false),
			EncryptedOnly:  attr.BoolToAPI(m.EncryptedOnly, false),
			VerifiedOnly:   attr.BoolToAPI(m.VerifiedOnly, false),
			ResyncCorrupt:  resyncCorrupt(m),
			RunOnMount:     attr.BoolToAPI(m.RunOnMount, false),
			UnmountOnDone:  attr.BoolToAPI(m.UnmountOnDone, false),
			RateIn:         m.RateIn.ValueStringPointer(),
			BurstIn:        m.BurstIn.ValueStringPointer(),
			RateOut:        m.RateOut.ValueStringPointer(),
			BurstOut:       m.BurstOut.ValueStringPointer(),
			WorkerThreads:  m.WorkerThreads.ValueInt64Pointer(),
		}
	},
	FromAPI: func(j pbs.SyncJob) model {
		return model{
			ID:             types.StringValue(j.ID),
			Store:          types.StringValue(j.Store),
			NS:             types.StringPointerValue(j.NS),
			SyncDirection:  types.StringPointerValue(j.SyncDirection),
			Remote:         types.StringPointerValue(j.Remote),
			RemoteStore:    types.StringValue(j.RemoteStore),
			RemoteNS:       types.StringPointerValue(j.RemoteNS),
			Owner:          types.StringPointerValue(j.Owner),
			Schedule:       types.StringPointerValue(j.Schedule),
			Comment:        types.StringPointerValue(j.Comment),
			MaxDepth:       types.Int64PointerValue(j.MaxDepth),
			GroupFilter:    attr.ListFromAPI(j.GroupFilter),
			TransferLast:   types.Int64PointerValue(j.TransferLast),
			RemoveVanished: attr.BoolFromAPI(j.RemoveVanished, false),
			EncryptedOnly:  attr.BoolFromAPI(j.EncryptedOnly, false),
			VerifiedOnly:   attr.BoolFromAPI(j.VerifiedOnly, false),
			ResyncCorrupt:  attr.BoolFromAPI(j.ResyncCorrupt, false),
			RunOnMount:     attr.BoolFromAPI(j.RunOnMount, false),
			UnmountOnDone:  attr.BoolFromAPI(j.UnmountOnDone, false),
			RateIn:         bytesize.PointerValue(j.RateIn),
			BurstIn:        bytesize.PointerValue(j.BurstIn),
			RateOut:        bytesize.PointerValue(j.RateOut),
			BurstOut:       bytesize.PointerValue(j.BurstOut),
			WorkerThreads:  types.Int64PointerValue(j.WorkerThreads),
		}
	},
}

// groupFilterPattern is the form of a group filter that PBS keeps as written. PBS also takes
// an "include:" prefix, but drops it.
var groupFilterPattern = regexp.MustCompile(`^(?:exclude:)?(?:type|group|regex):`)

// resyncCorrupt converts resync_corrupt for the API. The API can't clear it, so a pull job
// sends false; a push job doesn't support it, so it only sends true, which PBS rejects.
func resyncCorrupt(m model) *bool {
	if m.SyncDirection.ValueString() == "push" && !m.ResyncCorrupt.ValueBool() {
		return nil
	}
	v := m.ResyncCorrupt.ValueBool()
	return &v
}

func (r *syncJob) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sync_job"
}

func (r *syncJob) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A sync job: pulls backups from a remote or another local datastore into a " +
			"datastore, or pushes them from a datastore to a remote.\n\n" +
			"The privileges it needs depend on the direction. A pull job needs the role `DatastoreAdmin`, or " +
			"`Datastore.Audit` and `Datastore.Backup` (with `remove_vanished` also `Datastore.Prune`, with another " +
			"`owner` also `Datastore.Modify`), on `/datastore/{store}` or its namespace; and `RemoteSyncOperator` " +
			"on `/remote/{remote}/{remote_store}`, or for a local source `DatastoreReader` on " +
			"`/datastore/{remote_store}`. A push job needs `RemoteSyncPushOperator` (with `remove_vanished` " +
			"`RemoteDatastorePowerUser`) on `/remote/{remote}/{remote_store}` or its namespace, and " +
			"`DatastoreReader` on `/datastore/{store}` or its namespace.",
		Attributes: map[string]schema.Attribute{
			"id":    attr.ID("The job's ID."),
			"store": attr.Store("The local datastore: the target of a pull job, the source of a push job."),
			"ns":    attr.Namespace("The namespace in `store`."),
			"sync_direction": schema.StringAttribute{
				MarkdownDescription: "`pull` or `push`. Defaults to `pull`. Changing it replaces the resource: " +
					"PBS can't always turn a pull job into a push job.",
				Optional:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.OneOf("pull", "push")},
			},
			"remote": schema.StringAttribute{
				MarkdownDescription: "The remote, such as a `pbs_remote`'s `name`. Without it a pull job syncs " +
					"from another local datastore; a push job needs it.",
				Optional:   true,
				Validators: attr.IDValidators(),
			},
			"remote_store": schema.StringAttribute{
				MarkdownDescription: "The datastore on the remote, or the other local datastore: the source of a " +
					"pull job, the target of a push job.",
				Required:   true,
				Validators: attr.IDValidators(),
			},
			"remote_ns": attr.Namespace("The namespace in `remote_store`."),
			"owner": schema.StringAttribute{
				MarkdownDescription: "The user or API token that owns the backup groups that a pull job creates, " +
					"or whose backups a push job reads. Defaults to `root@pam`.",
				Optional:   true,
				Validators: attr.AuthIDValidators(),
			},
			"schedule": schema.StringAttribute{
				MarkdownDescription: "When the job runs, as a calendar event such as `hourly` or `*:0/15`. " +
					"Without a schedule the job only runs when started by hand.",
				Optional: true,
			},
			"comment": attr.Comment(),
			"max_depth": attr.MaxDepth("How many levels of namespaces below the source namespace to sync: `0` " +
				"syncs only that namespace. Defaults to all of them."),
			"group_filter": schema.ListAttribute{
				MarkdownDescription: "Which backup groups to sync, such as `type:vm`, `group:vm/100`, " +
					"`regex:^ct/1..$`, or one of them prefixed with `exclude:`. Defaults to all groups.",
				ElementType: types.StringType,
				Optional:    true,
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.ValueStringsAre(stringvalidator.RegexMatches(groupFilterPattern,
						"must start with type:, group: or regex:, optionally after exclude: (PBS drops include:)")),
				},
			},
			"transfer_last": schema.Int64Attribute{
				MarkdownDescription: "Only sync the last this many snapshots of each group. Defaults to all of them.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"remove_vanished": attr.Bool("Whether to delete the backups in the target that aren't in the "+
				"source anymore.", false),
			"encrypted_only": attr.Bool("Whether to only sync encrypted snapshots.", false),
			"verified_only":  attr.Bool("Whether to only sync verified snapshots.", false),
			"resync_corrupt": attr.Bool("Whether a pull job syncs snapshots again whose verification failed. "+
				"Push jobs don't support it.", false),
			"run_on_mount": attr.Bool("Whether the job runs when its removable datastore is mounted.", false),
			"unmount_on_done": attr.Bool("Whether to unmount the removable datastore when the job is done.",
				false),
			"rate_in":        bytesize.Attribute("The limit on the rate of incoming data, per second."),
			"burst_in":       bytesize.Attribute("The limit on bursts of incoming data."),
			"rate_out":       bytesize.Attribute("The limit on the rate of outgoing data, per second."),
			"burst_out":      bytesize.Attribute("The limit on bursts of outgoing data."),
			"worker_threads": attr.Threads("The number of threads that sync groups.", 1),
		},
	}
}

func (r *syncJob) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *syncJob) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	object.Create(ctx, r.client, req, resp)
}

func (r *syncJob) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *syncJob) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	object.Update(ctx, r.client, req, resp)
}

func (r *syncJob) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	object.Delete(ctx, r.client, req, resp)
}

func (r *syncJob) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
