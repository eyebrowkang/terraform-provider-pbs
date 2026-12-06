// Package bytesize is a string attribute type for PBS's byte sizes, such as "10 MiB".
//
// PBS keeps a byte size in its own format: "10MiB" becomes "10 MiB", "1048576" becomes
// "1048576 B", and "1.23456 GB" becomes "1.235 GB". Two values are the same if PBS writes
// them the same way, so the configuration can use any form that PBS accepts.
package bytesize

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.StringTypable                    = Type{}
	_ basetypes.StringValuableWithSemanticEquals = Value{}
	_ xattr.ValidateableAttribute                = Value{}
)

// Attribute is an optional byte size of up to 64 characters.
func Attribute(description string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: description + " A byte size, such as `10 MiB` or `1.5 GB`.",
		CustomType:          Type{},
		Optional:            true,
		Validators:          []validator.String{stringvalidator.LengthBetween(1, 64)},
	}
}

// Type is the attribute type.
type Type struct {
	basetypes.StringType
}

func (t Type) Equal(o attr.Type) bool {
	other, ok := o.(Type)
	return ok && t.StringType.Equal(other.StringType)
}

func (t Type) String() string { return "bytesize.Type" }

func (t Type) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return Value{StringValue: in}, nil
}

func (t Type) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	v, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	return Value{StringValue: v.(basetypes.StringValue)}, nil
}

func (t Type) ValueType(context.Context) attr.Value { return Value{} }

// Value is a byte size.
type Value struct {
	basetypes.StringValue
}

// PointerValue returns a Value for an optional property: null if p is nil.
func PointerValue(p *string) Value {
	return Value{StringValue: basetypes.NewStringPointerValue(p)}
}

func (v Value) Equal(o attr.Value) bool {
	other, ok := o.(Value)
	return ok && v.StringValue.Equal(other.StringValue)
}

func (v Value) Type(context.Context) attr.Type { return Type{} }

// StringSemanticEquals reports whether PBS writes both values the same way.
func (v Value) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	other, ok := newValuable.(Value)
	if !ok {
		return false, nil
	}
	a, errA := Canonical(v.ValueString())
	b, errB := Canonical(other.ValueString())
	return errA == nil && errB == nil && a == b, nil
}

func (v Value) ValidateAttribute(_ context.Context, req xattr.ValidateAttributeRequest, resp *xattr.ValidateAttributeResponse) {
	if v.IsNull() || v.IsUnknown() {
		return
	}
	if _, err := Canonical(v.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Byte Size", err.Error())
	}
}

// number is a non-negative decimal number. PBS also takes forms such as "1e3" and "inf",
// which the provider doesn't.
var number = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)$`)

// Canonical returns a byte size the way PBS writes it: the number rounded to three decimals,
// a space and the unit. It parses like PBS, step by step: an optional "b" or "B", an optional
// "i" for a binary unit, an optional unit letter in either case, whitespace, and the number.
func Canonical(s string) (string, error) {
	n := s
	if strings.HasSuffix(n, "b") || strings.HasSuffix(n, "B") {
		n = n[:len(n)-1]
	}
	binary := strings.HasSuffix(n, "i")
	n = strings.TrimSuffix(n, "i")
	unit := "B"
	if last := len(n) - 1; last >= 0 && strings.ContainsRune("kKmMgGtTpP", rune(n[last])) {
		unit = strings.ToUpper(n[last:])
		if binary {
			unit += "i"
		}
		unit += "B"
		n = n[:last]
	}
	n = strings.TrimRightFunc(n, unicode.IsSpace)
	if !number.MatchString(n) {
		return "", fmt.Errorf("%q isn't a byte size, such as \"10 MiB\" or \"1.5 GB\"", s)
	}
	f, err := strconv.ParseFloat(n, 64)
	if err != nil {
		return "", fmt.Errorf("%q isn't a byte size: %w", s, err)
	}
	return strconv.FormatFloat(math.Round(f*1000)/1000, 'f', -1, 64) + " " + unit, nil
}
