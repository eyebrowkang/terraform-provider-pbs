package attr

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTrimmed(t *testing.T) {
	for _, tc := range []struct {
		value types.String
		valid bool
	}{
		{types.StringNull(), true},
		{types.StringUnknown(), true},
		{types.StringValue("a"), true},
		{types.StringValue("a b"), true},
		{types.StringValue(""), false},
		{types.StringValue(" "), false},
		{types.StringValue(" a"), false},
		{types.StringValue("a "), false},
		{types.StringValue("a\u00a0"), false}, // no-break space, which Rust's trim also trims
	} {
		var resp validator.StringResponse
		trimmed{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("comment"), ConfigValue: tc.value}, &resp)
		if resp.Diagnostics.HasError() == tc.valid {
			t.Errorf("%s: valid = %v, want %v", tc.value, !resp.Diagnostics.HasError(), tc.valid)
		}
	}
}
