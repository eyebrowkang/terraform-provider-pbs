// Package attr holds the attributes that several resources share, with PBS's constraints,
// and the conversions they need.
package attr

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PBS's patterns.
var (
	idPattern        = regexp.MustCompile(`^(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)$`)
	commentPattern   = regexp.MustCompile(`^[[:^cntrl:]]*$`)
	multiLinePattern = regexp.MustCompile(`\A(?:[^\p{Cc}]|\n)*\z`)
	userIDPattern    = regexp.MustCompile(`^(?:[^\s:/[:cntrl:]]+)@(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)$`)
	tokenIDPattern   = regexp.MustCompile(`^(?:[^\s:/[:cntrl:]]+)@(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)!(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)$`)
	authIDPattern    = regexp.MustCompile(`^(?:(?:[^\s:/[:cntrl:]]+)@(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)|(?:[^\s:/[:cntrl:]]+)@(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)!(?:[A-Za-z0-9_][A-Za-z0-9._\-]*))$`)
	nsPattern        = regexp.MustCompile(`^(?:(?:(?:[A-Za-z0-9_][A-Za-z0-9._\-]*)/){0,7}(?:[A-Za-z0-9_][A-Za-z0-9._\-]*))?$`)
)

// IDValidators check an ID, such as a job's or a datastore's.
func IDValidators() []validator.String {
	return []validator.String{stringvalidator.LengthBetween(3, 32), stringvalidator.RegexMatches(idPattern, "")}
}

// ID is the object's ID, such as a job's: required, and changing it replaces the object.
func ID(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " Changing it replaces the resource.",
		Required:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		Validators:          IDValidators(),
	}
}

// Store is the datastore that an object such as a job belongs to.
func Store(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description,
		Required:            true,
		Validators:          IDValidators(),
	}
}

// UserIDValidators check a user ID, such as "sync@pbs".
func UserIDValidators() []validator.String {
	return []validator.String{stringvalidator.LengthBetween(3, 64), stringvalidator.RegexMatches(userIDPattern, "")}
}

// TokenIDValidators check an API token ID, such as "sync@pbs!main".
func TokenIDValidators() []validator.String {
	return []validator.String{stringvalidator.LengthBetween(3, 64), stringvalidator.RegexMatches(tokenIDPattern, "")}
}

// AuthIDValidators check a user ID or an API token ID, such as "sync@pbs" or "sync@pbs!main".
func AuthIDValidators() []validator.String {
	return []validator.String{stringvalidator.LengthBetween(3, 64), stringvalidator.RegexMatches(authIDPattern, "")}
}

// Comment is a single-line comment of up to 128 characters. It can't be empty or start or end
// with whitespace: PBS trims a comment on update, and drops it if that leaves it empty.
func Comment() schema.StringAttribute {
	return comment("A comment.", 128, commentPattern)
}

// MultiLineComment is a comment of up to 8192 characters that can span lines, such as a
// datastore's. Like Comment, it can't be empty or start or end with whitespace.
func MultiLineComment() schema.StringAttribute {
	return comment("A comment, which can span lines.", 8192, multiLinePattern)
}

func comment(description string, maxLength int, pattern *regexp.Regexp) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description,
		Optional:            true,
		Validators: []validator.String{
			stringvalidator.LengthAtMost(maxLength),
			stringvalidator.RegexMatches(pattern, ""),
			trimmed{},
		},
	}
}

// Secret wraps a validator of a secret, such as a password, so that its error doesn't repeat
// the value: validators such as stringvalidator.RegexMatches quote the value they reject,
// and Sensitive doesn't hide it there.
func Secret(v validator.String) validator.String {
	return secret{v}
}

type secret struct {
	validator.String
}

func (s secret) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	var inner validator.StringResponse
	s.String.ValidateString(ctx, req, &inner)
	if inner.Diagnostics.HasError() {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value",
			fmt.Sprintf("Attribute %s %s.", req.Path, s.Description(ctx)))
	}
}

// trimmed checks that a string isn't empty and doesn't start or end with whitespace.
// strings.TrimSpace trims the same characters as Rust's trim, which PBS uses: those with
// Unicode's White_Space property.
type trimmed struct{}

func (trimmed) Description(context.Context) string {
	return "value must not be empty or start or end with whitespace"
}

func (v trimmed) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v trimmed) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	s := req.ConfigValue.ValueString()
	if s == "" || strings.TrimSpace(s) != s {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value",
			fmt.Sprintf("Attribute %s %s, got: %q", req.Path, v.Description(ctx), s))
	}
}

// Namespace is a namespace in a datastore, such as "a/b". It can't be empty: unset is the root
// namespace, and PBS treats an empty one differently on create and update.
func Namespace(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " Leave it unset for the datastore's root namespace.",
		Optional:            true,
		Validators:          NamespaceValidators(),
	}
}

// NamespaceValidators check a namespace's path, such as "a/b". It can't be empty: that's the
// root namespace.
func NamespaceValidators() []validator.String {
	return []validator.String{
		stringvalidator.LengthAtLeast(1),
		stringvalidator.LengthAtMost(256),
		stringvalidator.RegexMatches(nsPattern, ""),
	}
}

// MaxDepth is how many levels of namespaces below a namespace a job covers.
func MaxDepth(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description,
		Optional:            true,
		Validators:          []validator.Int64{int64validator.Between(0, 7)},
	}
}

// Threads is a number of threads, from 1 to 32, with PBS's default.
func Threads(description string, def int) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: fmt.Sprintf("%s Defaults to `%d`.", description, def),
		Optional:            true,
		Validators:          []validator.Int64{int64validator.Between(1, 32)},
	}
}

// Bool is a boolean with PBS's default. It's never null: PBS doesn't keep a boolean set to its
// default, so BoolToAPI writes the default by clearing the property, and BoolFromAPI reads an
// unset property as the default.
func Bool(description string, def bool) schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: fmt.Sprintf("%s Defaults to `%t`.", description, def),
		Optional:            true,
		Computed:            true,
		Default:             booldefault.StaticBool(def),
	}
}

// BoolToAPI converts a Bool attribute for the API: nil for the default.
func BoolToAPI(v types.Bool, def bool) *bool {
	if v.ValueBool() == def {
		return nil
	}
	b := v.ValueBool()
	return &b
}

// BoolFromAPI converts a property for a Bool attribute: the default when it isn't set.
func BoolFromAPI(v *bool, def bool) types.Bool {
	if v == nil {
		return types.BoolValue(def)
	}
	return types.BoolValue(*v)
}

// Expire is when an account or a token expires, in seconds since the epoch, with 0 for never.
// PBS can't clear it, but stores 0 as unset, so it works like a Bool: it defaults to 0 and is
// never null (Int64ToAPI, Int64FromAPI).
func Expire(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description + " In seconds since the epoch; `0` means never. Defaults to `0`.",
		Optional:            true,
		Computed:            true,
		Default:             int64default.StaticInt64(0),
		Validators:          []validator.Int64{int64validator.AtLeast(0)},
	}
}

// Int64ToAPI converts an integer attribute with a default for the API: nil for the default.
func Int64ToAPI(v types.Int64, def int64) *int64 {
	if v.ValueInt64() == def {
		return nil
	}
	return v.ValueInt64Pointer()
}

// Int64FromAPI converts a property for an integer attribute with a default: the default when
// it isn't set.
func Int64FromAPI(v *int64, def int64) types.Int64 {
	if v == nil {
		return types.Int64Value(def)
	}
	return types.Int64Value(*v)
}

// ListToAPI converts a list attribute for the API: nil when it isn't set. A list can't be
// empty (listvalidator.SizeAtLeast(1)): PBS keeps an empty list as not set.
func ListToAPI(l []types.String) []string {
	if len(l) == 0 {
		return nil
	}
	out := make([]string, len(l))
	for i, v := range l {
		out[i] = v.ValueString()
	}
	return out
}

// ListFromAPI converts a list property for a list attribute: null when it isn't set.
func ListFromAPI(l []string) []types.String {
	if len(l) == 0 {
		return nil
	}
	out := make([]types.String, len(l))
	for i, v := range l {
		out[i] = types.StringValue(v)
	}
	return out
}
