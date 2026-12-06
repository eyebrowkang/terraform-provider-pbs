// Package user is the pbs_user resource.
package user

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/attr"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/resources/crud"
)

var (
	_ resource.ResourceWithConfigure   = (*user)(nil)
	_ resource.ResourceWithImportState = (*user)(nil)
)

// PBS's pattern for names and the e-mail address.
var textPattern = regexp.MustCompile(`^[[:^cntrl:]]*$`)

// New returns the resource.
func New() resource.Resource {
	return &user{}
}

type user struct {
	client *pbs.Client
}

type model struct {
	UserID    types.String `tfsdk:"userid"`
	Comment   types.String `tfsdk:"comment"`
	Enable    types.Bool   `tfsdk:"enable"`
	Expire    types.Int64  `tfsdk:"expire"`
	Firstname types.String `tfsdk:"firstname"`
	Lastname  types.String `tfsdk:"lastname"`
	Email     types.String `tfsdk:"email"`
}

var object = crud.Object[model, pbs.User]{
	Kind:    "user",
	Section: (*pbs.Client).Users,
	ID:      func(m model) string { return m.UserID.ValueString() },
	ToAPI: func(m model) pbs.User {
		return pbs.User{
			UserID:    m.UserID.ValueString(),
			Comment:   m.Comment.ValueStringPointer(),
			Enable:    attr.BoolToAPI(m.Enable, true),
			Expire:    expireToAPI(m.Expire),
			Firstname: m.Firstname.ValueStringPointer(),
			Lastname:  m.Lastname.ValueStringPointer(),
			Email:     m.Email.ValueStringPointer(),
		}
	},
	FromAPI: func(u pbs.User) model {
		return model{
			UserID:    types.StringValue(u.UserID),
			Comment:   types.StringPointerValue(u.Comment),
			Enable:    attr.BoolFromAPI(u.Enable, true),
			Expire:    expireFromAPI(u.Expire),
			Firstname: types.StringPointerValue(u.Firstname),
			Lastname:  types.StringPointerValue(u.Lastname),
			Email:     types.StringPointerValue(u.Email),
		}
	},
}

// expireToAPI and expireFromAPI convert expire, which is never null: 0, never, is unset on
// PBS.
func expireToAPI(v types.Int64) *int64 {
	if v.ValueInt64() == 0 {
		return nil
	}
	return v.ValueInt64Pointer()
}

func expireFromAPI(v *int64) types.Int64 {
	if v == nil {
		return types.Int64Value(0)
	}
	return types.Int64Value(*v)
}

func (r *user) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_user"
}

func (r *user) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	text := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: description,
			Optional:            true,
			Validators: []validator.String{
				stringvalidator.LengthBetween(2, 64),
				stringvalidator.RegexMatches(textPattern, ""),
			},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A user. It has no password: users that only use API tokens don't need one, and " +
			"a person sets their own. Deleting a user also deletes its API tokens and their ACL entries.\n\n" +
			"Managing it needs `Permissions.Modify` on `/access/users`, and reading it `Sys.Audit` there. " +
			"The role `Admin` on `/access/users` has them.",
		Attributes: map[string]schema.Attribute{
			"userid": schema.StringAttribute{
				MarkdownDescription: "The user's ID, `name@realm`, such as `pve@pbs`. The realm must exist. " +
					"Changing it replaces the resource.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    attr.UserIDValidators(),
			},
			"comment": attr.Comment(),
			"enable":  attr.Bool("Whether the user can log in and use its API tokens.", true),
			"expire": schema.Int64Attribute{
				MarkdownDescription: "When the account expires, in seconds since the epoch. `0` means never. " +
					"Defaults to `0`.",
				Optional:   true,
				Computed:   true,
				Default:    int64default.StaticInt64(0),
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"firstname": text("The user's first name."),
			"lastname":  text("The user's last name."),
			"email":     text("The user's e-mail address."),
		},
	}
}

func (r *user) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData != nil {
		r.client = req.ProviderData.(*pbs.Client)
	}
}

func (r *user) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	object.Create(ctx, r.client, req, resp)
}

func (r *user) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	object.Read(ctx, r.client, req, resp)
}

func (r *user) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	object.Update(ctx, r.client, req, resp)
}

func (r *user) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	object.Delete(ctx, r.client, req, resp)
}

func (r *user) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("userid"), req, resp)
}
