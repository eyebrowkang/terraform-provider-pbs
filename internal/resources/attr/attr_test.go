package attr

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"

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

func TestSecretDoesNotRepeatTheValue(t *testing.T) {
	v := Secret(stringvalidator.RegexMatches(regexp.MustCompile(`^[[:^cntrl:]]*$`), ""))
	var resp validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("password_wo"),
		ConfigValue: types.StringValue("s3cret\n"),
	}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("no error")
	}
	for _, d := range resp.Diagnostics {
		if strings.Contains(d.Summary()+d.Detail(), "s3cret") {
			t.Errorf("the error repeats the value: %s: %s", d.Summary(), d.Detail())
		}
	}
}
