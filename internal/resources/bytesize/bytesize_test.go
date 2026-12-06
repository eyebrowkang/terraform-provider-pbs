package bytesize

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestCanonical(t *testing.T) {
	// PBS's own test cases (proxmox-human-byte), and what PBS returned for the values in
	// the comments.
	for in, want := range map[string]string{
		"14":         "14 B",
		"14.4":       "14.4 B",
		"14.4567":    "14.457 B",
		"1300b":      "1300 B",
		"1300 B":     "1300 B",
		"1.5kb":      "1.5 KB",
		"1.654321MB": "1.654 MB",
		"2.0GB":      "2 GB",
		"1.4tb":      "1.4 TB",
		"2Ki":        "2 KiB",
		"2kib":       "2 KiB",
		"2.3456MiB":  "2.346 MiB",
		"4gib":       "4 GiB",
		"10MiB":      "10 MiB", // PBS: "10 MiB"
		"1048576":    "1048576 B",
		"1.5 GB":     "1.5 GB",
		"2i":         "2 B", // an "i" without a unit letter is ignored, as by PBS
		"0":          "0 B",
		".5K":        "0.5 KB",
		"5.":         "5 B",
		"10\u00a0M":  "10 MB", // Unicode whitespace before the unit is trimmed, as by Rust's trim_end
	} {
		got, err := Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestCanonicalInvalid(t *testing.T) {
	for _, in := range []string{"", "B", "-10", "10 MIB", "1bB", " 10", "ten", "1e3", "inf", "NaN", "10 XB", "0x10"} {
		if got, err := Canonical(in); err == nil {
			t.Errorf("Canonical(%q) = %q, want an error", in, got)
		}
	}
}

func TestSemanticEquals(t *testing.T) {
	ctx := context.Background()
	v := func(s string) Value { return Value{StringValue: basetypes.NewStringValue(s)} }
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"10MiB", "10 MiB", true},
		{"1048576", "1048576 B", true},
		{"14.4567", "14.457 B", true},
		{"1 MiB", "1048576 B", false}, // the same number of bytes, but PBS keeps the unit
		{"1 MB", "1 MiB", false},
		{"bogus", "bogus", false},
	} {
		got, diags := v(tc.a).StringSemanticEquals(ctx, v(tc.b))
		if diags.HasError() || got != tc.want {
			t.Errorf("%q and %q: semantically equal = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}
