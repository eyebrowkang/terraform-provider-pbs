package conformance

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/provider"
)

// spec says how a resource maps to PBS's API.
type spec struct {
	// create and update are the endpoints, such as "POST /config/prune" and
	// "PUT /config/prune/{id}". The update path's parameters are the object's identity.
	// Objects that PBS can't update have no update endpoint.
	create, update string
	// providerOnly are the attributes that aren't API properties, with the reason.
	providerOnly map[string]string
	// unmodeled are the API properties that the resource doesn't have, with the reason.
	unmodeled map[string]string
	// replaces are the attributes that replace the resource although the API can update
	// them, with the reason.
	replaces map[string]string
	// uncleared are the optional properties that the API can't clear, with what the
	// provider does instead.
	uncleared map[string]string
	// createOnly are the parameters of create that aren't properties of the object, with
	// the reason: they only change how it's created, so changing them later does nothing.
	createOnly map[string]string
}

// specs lists every resource of the provider.
var specs = map[string]spec{
	"pbs_datastore": {
		create: "POST /config/datastore",
		update: "PUT /config/datastore/{name}",
		unmodeled: map[string]string{
			"backend":                 "S3 datastores aren't supported yet",
			"notification-thresholds": "S3 datastores aren't supported yet",
			"counter-reset-schedule":  "S3 datastores aren't supported yet",
			"backing-device":          "removable datastores aren't supported yet",
			"gc-on-unmount":           "removable datastores aren't supported yet",
			"overwrite-in-use":        "removable and S3 datastores aren't supported yet",
			"maintenance-mode":        "maintenance is an operation, set in the web interface",
			"notify":                  "legacy e-mail notifications; the notification system uses matchers",
			"notify-user":             "legacy e-mail notifications; the notification system uses matchers",
			"notification-mode":       "legacy e-mail notifications; the notification system uses matchers",
			"tuning":                  "a property string that needs its own design, added when needed",
			"max-snapshot-time-skew":  "added when needed",
			"prune-schedule":          "replaced by prune jobs: PBS turns it into one on create and rejects it on update",
			"keep-last":               "see prune-schedule",
			"keep-hourly":             "see prune-schedule",
			"keep-daily":              "see prune-schedule",
			"keep-weekly":             "see prune-schedule",
			"keep-monthly":            "see prune-schedule",
			"keep-yearly":             "see prune-schedule",
		},
		createOnly: map[string]string{
			"reuse-datastore": "creates the datastore in a directory that holds one already",
		},
	},
	"pbs_namespace": {
		create: "POST /admin/datastore/{store}/namespace",
		providerOnly: map[string]string{
			"ns": "the namespace's path, by which PBS names it everywhere but on create",
		},
		unmodeled: map[string]string{
			"name":   "set through ns: its last part",
			"parent": "set through ns: all but its last part",
		},
	},
	"pbs_prune_job": {
		create: "POST /config/prune",
		update: "PUT /config/prune/{id}",
	},
	"pbs_verify_job": {
		create: "POST /config/verify",
		update: "PUT /config/verify/{id}",
	},
	"pbs_remote": {
		create: "POST /config/remote",
		update: "PUT /config/remote/{name}",
	},
	"pbs_sync_job": {
		create: "POST /config/sync",
		update: "PUT /config/sync/{id}",
		unmodeled: map[string]string{
			"active-encryption-key": "PBS moves a replaced key into associated-key, which needs its own design",
			"associated-key":        "see active-encryption-key",
		},
		replaces: map[string]string{
			"sync_direction": "a pull job with resync-corrupt can't become a push job: PBS can't clear it, and push jobs reject it",
		},
		uncleared: map[string]string{
			"resync-corrupt": "the provider sends false",
		},
	},
	"pbs_user": {
		create: "POST /access/users",
		update: "PUT /access/users/{userid}",
		unmodeled: map[string]string{
			"password": "users of API tokens need none, and a person sets their own",
		},
		uncleared: map[string]string{
			"enable": "the provider sends true, which PBS stores as unset",
			"expire": "the provider sends 0, which PBS stores as unset",
		},
	},
}

func TestEveryResourceHasASpec(t *testing.T) {
	schemas := resourceSchemas(t)
	for name := range schemas {
		if _, ok := specs[name]; !ok {
			t.Errorf("%s has no spec in conformance_test.go", name)
		}
	}
	for name := range specs {
		if _, ok := schemas[name]; !ok {
			t.Errorf("spec for %s, which the provider doesn't have", name)
		}
	}
}

func TestResourcesMatchAPI(t *testing.T) {
	api := loadAPISchema(t)
	for name, s := range resourceSchemas(t) {
		sp, ok := specs[name]
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			checkResource(t, api, sp, s)
			checkWriteOnly(t, s)
			checkSecretsStaySecret(t, s)
		})
	}
}

func checkResource(t *testing.T, api apiSchema, sp spec, s schema.Schema) {
	create := api.endpoint(t, sp.create)
	update := map[string]property{}
	if sp.update != "" {
		update = api.endpoint(t, sp.update)
	}
	var deletable []string
	if d, ok := update["delete"]; ok && d.Items != nil {
		deletable = d.Items.Enum
	}
	identity := pathParameters(sp.update)

	for apiName, reason := range sp.unmodeled {
		if _, ok := create[apiName]; !ok {
			t.Errorf("unmodeled %s (%s) isn't a property of %s", apiName, reason, sp.create)
		}
		if _, ok := s.Attributes[attributeName(apiName)]; ok {
			t.Errorf("unmodeled %s is an attribute", apiName)
		}
	}
	for attrName, reason := range sp.replaces {
		if a, ok := s.Attributes[attrName]; !ok || !hasRequiresReplace(a) {
			t.Errorf("replaces %s (%s) isn't an attribute that replaces the resource", attrName, reason)
		}
	}
	for apiName, reason := range sp.uncleared {
		if slices.Contains(deletable, apiName) {
			t.Errorf("uncleared %s (%s): the API can clear it", apiName, reason)
		}
	}
	for apiName, reason := range sp.createOnly {
		if hasKey(update, apiName) {
			t.Errorf("create-only %s (%s): the API can update it", apiName, reason)
		}
	}
	for attrName, reason := range sp.providerOnly {
		if _, ok := s.Attributes[attrName]; !ok {
			t.Errorf("provider-only %s (%s) isn't an attribute", attrName, reason)
		}
	}

	for _, apiName := range sortedKeys(create) {
		attrName := attributeName(apiName)
		if _, ok := s.Attributes[attrName+"_wo"]; ok {
			attrName += "_wo"
		}
		attr, ok := s.Attributes[attrName]
		if !ok {
			if _, ok := sp.unmodeled[apiName]; !ok {
				t.Errorf("%s isn't an attribute and isn't listed as unmodeled", apiName)
			}
			continue
		}
		checkAttribute(t, attrName, attr, create[apiName], attributeFacts{
			createOnly: hasKey(sp.createOnly, apiName),
			identity:   slices.Contains(identity, apiName),
			updatable:  hasKey(update, apiName) && !slices.Contains(identity, apiName) && !hasKey(sp.replaces, attrName),
			deletable:  slices.Contains(deletable, apiName) || hasKey(sp.uncleared, apiName),
		})
	}
	for _, attrName := range sortedKeys(s.Attributes) {
		if strings.HasSuffix(attrName, "_wo_version") {
			continue
		}
		if _, ok := create[apiName(strings.TrimSuffix(attrName, "_wo"))]; !ok {
			if _, ok := sp.providerOnly[attrName]; !ok {
				t.Errorf("attribute %s isn't a property of %s and isn't listed as provider-only", attrName, sp.create)
			}
		}
	}
}

// checkSecretsStaySecret checks that the validators of sensitive attributes don't repeat
// the value in their errors.
func checkSecretsStaySecret(t *testing.T, s schema.Schema) {
	ctx := context.Background()
	// Too long, and with control characters: it fails length and pattern validators.
	value := strings.Repeat("\x01leaked", 200)
	for _, name := range sortedKeys(s.Attributes) {
		a, ok := s.Attributes[name].(schema.StringAttribute)
		if !ok || !a.Sensitive {
			continue
		}
		for _, v := range a.Validators {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{Path: path.Root(name), ConfigValue: types.StringValue(value)}, &resp)
			for _, d := range resp.Diagnostics {
				if strings.Contains(d.Summary()+d.Detail(), "leaked") {
					t.Errorf("%s: the validator %q repeats the value in its error", name, v.Description(ctx))
				}
			}
		}
	}
}

// checkWriteOnly checks that the write-only attributes are the ones named x_wo, each with an
// x_wo_version, and that they're sensitive. A version attribute is the only way to change one.
func checkWriteOnly(t *testing.T, s schema.Schema) {
	for _, name := range sortedKeys(s.Attributes) {
		attr := s.Attributes[name]
		switch {
		case strings.HasSuffix(name, "_wo"):
			if !attr.IsWriteOnly() || !attr.IsSensitive() {
				t.Errorf("%s: write-only = %v and sensitive = %v, want both", name, attr.IsWriteOnly(), attr.IsSensitive())
			}
			if v, ok := s.Attributes[name+"_version"]; !ok || attributeType(v) != "int64" || !v.IsOptional() {
				t.Errorf("%s: no optional int64 %s_version", name, name)
			}
		case strings.HasSuffix(name, "_wo_version"):
			if _, ok := s.Attributes[strings.TrimSuffix(name, "_version")]; !ok {
				t.Errorf("%s: no %s", name, strings.TrimSuffix(name, "_version"))
			}
		case attr.IsWriteOnly():
			t.Errorf("%s: write-only, but its name doesn't end with _wo", name)
		}
	}
}

type attributeFacts struct {
	createOnly, identity, updatable, deletable bool
}

func checkAttribute(t *testing.T, name string, attr schema.Attribute, p property, facts attributeFacts) {
	t.Helper()
	ctx := context.Background()

	wantType := map[string]string{"string": "string", "integer": "int64", "boolean": "bool", "array": "list"}[p.Type]
	if got := attributeType(attr); got != wantType {
		t.Errorf("%s: type %s, want %s for the API's %s", name, got, wantType, p.Type)
	}

	required := p.Optional == 0
	if attr.IsRequired() != required {
		t.Errorf("%s: required = %v, the API says %v", name, attr.IsRequired(), required)
	}

	// A boolean has PBS's default and is never null; PBS reads a boolean without a default
	// that isn't set as false. Other attributes have a default only when PBS can't clear them
	// but stores the default as unset, such as a user's expire. Nothing else is computed: PBS
	// doesn't generate these values.
	if def, ok := attributeDefault(attr); ok || p.Type == "boolean" {
		apiDefault := p.Default
		if p.Type == "boolean" && apiDefault == nil {
			apiDefault = false
		}
		switch {
		case !ok:
			t.Errorf("%s: no default, want %v", name, apiDefault)
		case apiDefault == nil:
			t.Errorf("%s: default %v, but the API has none", name, def)
		case fmt.Sprint(def) != fmt.Sprint(apiDefault):
			t.Errorf("%s: default %v, the API's is %v", name, def, apiDefault)
		}
	} else if attr.IsComputed() {
		t.Errorf("%s: computed, but PBS doesn't generate it", name)
	}

	replaces := hasRequiresReplace(attr)
	switch {
	case facts.createOnly && replaces:
		t.Errorf("%s: only matters on create, but changing it replaces the resource", name)
	case facts.createOnly:
	case facts.identity && !replaces:
		t.Errorf("%s: part of the object's path, but changing it doesn't replace the resource", name)
	case !facts.identity && !facts.updatable && !replaces:
		t.Errorf("%s: the API can't update it, but changing it doesn't replace the resource", name)
	case facts.updatable && replaces:
		t.Errorf("%s: the API can update it, but changing it replaces the resource", name)
	}
	if !required && !replaces && !facts.deletable && !facts.createOnly {
		t.Errorf("%s: optional, but the API can't clear it", name)
	}

	got := validatorDescriptions(attr)
	want := expectedValidators(t, name, p)
	if p.Type == "array" {
		// A list can't be empty: unset means none.
		want = append(want, listvalidator.SizeAtLeast(1).Description(ctx))
	}
	for _, want := range want {
		if !slices.Contains(got, want) {
			t.Errorf("%s: no validator %q; it has %q", name, want, got)
		}
	}
}

// expectedValidators returns the descriptions of the validators that a property's
// constraints call for.
func expectedValidators(t *testing.T, name string, p property) []string {
	ctx := context.Background()
	var want []string
	switch {
	case p.MinLength != nil && p.MaxLength != nil:
		want = append(want, stringvalidator.LengthBetween(*p.MinLength, *p.MaxLength).Description(ctx))
	case p.MinLength != nil:
		want = append(want, stringvalidator.LengthAtLeast(*p.MinLength).Description(ctx))
	case p.MaxLength != nil:
		want = append(want, stringvalidator.LengthAtMost(*p.MaxLength).Description(ctx))
	}
	if p.Pattern != "" {
		re, err := regexp.Compile(strings.TrimSuffix(strings.TrimPrefix(p.Pattern, "/"), "/"))
		if err != nil {
			t.Errorf("%s: the API's pattern %s isn't a Go regular expression: %v", name, p.Pattern, err)
		} else {
			want = append(want, stringvalidator.RegexMatches(re, "").Description(ctx))
		}
	}
	if len(p.Enum) > 0 {
		want = append(want, stringvalidator.OneOf(p.Enum...).Description(ctx))
	}
	switch {
	case p.Minimum != nil && p.Maximum != nil:
		want = append(want, int64validator.Between(*p.Minimum, *p.Maximum).Description(ctx))
	case p.Minimum != nil:
		want = append(want, int64validator.AtLeast(*p.Minimum).Description(ctx))
	case p.Maximum != nil:
		want = append(want, int64validator.AtMost(*p.Maximum).Description(ctx))
	}
	return want
}

func resourceSchemas(t *testing.T) map[string]schema.Schema {
	t.Helper()
	ctx := context.Background()
	out := map[string]schema.Schema{}
	for _, newResource := range provider.New("test")().Resources(ctx) {
		r := newResource()
		var meta resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "pbs"}, &meta)
		var s resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &s)
		if s.Diagnostics.HasError() {
			t.Fatalf("%s: %v", meta.TypeName, s.Diagnostics)
		}
		out[meta.TypeName] = s.Schema
	}
	return out
}

func attributeType(attr schema.Attribute) string {
	switch a := attr.(type) {
	case schema.StringAttribute:
		return "string"
	case schema.Int64Attribute:
		return "int64"
	case schema.BoolAttribute:
		return "bool"
	case schema.ListAttribute:
		if a.ElementType == types.StringType {
			return "list"
		}
	}
	return fmt.Sprintf("%T", attr)
}

// attributeDefault returns the attribute's static default, if it has one.
func attributeDefault(attr schema.Attribute) (any, bool) {
	ctx := context.Background()
	switch a := attr.(type) {
	case schema.BoolAttribute:
		if a.Default != nil {
			var resp defaults.BoolResponse
			a.Default.DefaultBool(ctx, defaults.BoolRequest{Path: path.Root("x")}, &resp)
			return resp.PlanValue.ValueBool(), true
		}
	case schema.Int64Attribute:
		if a.Default != nil {
			var resp defaults.Int64Response
			a.Default.DefaultInt64(ctx, defaults.Int64Request{Path: path.Root("x")}, &resp)
			return resp.PlanValue.ValueInt64(), true
		}
	}
	return nil, false
}

func validatorDescriptions(attr schema.Attribute) []string {
	ctx := context.Background()
	var out []string
	switch a := attr.(type) {
	case schema.StringAttribute:
		for _, v := range a.Validators {
			out = append(out, v.Description(ctx))
		}
	case schema.Int64Attribute:
		for _, v := range a.Validators {
			out = append(out, v.Description(ctx))
		}
	case schema.ListAttribute:
		for _, v := range a.Validators {
			out = append(out, v.Description(ctx))
		}
	}
	return out
}

func hasRequiresReplace(attr schema.Attribute) bool {
	ctx := context.Background()
	want := stringplanmodifier.RequiresReplace().Description(ctx)
	if a, ok := attr.(schema.StringAttribute); ok {
		for _, m := range a.PlanModifiers {
			if m.Description(ctx) == want {
				return true
			}
		}
	}
	return false
}

// pathParameters returns the {parameters} of an endpoint's path.
func pathParameters(endpoint string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`\{([^}]+)\}`).FindAllStringSubmatch(endpoint, -1) {
		out = append(out, m[1])
	}
	return out
}

// attributeName and apiName convert between API properties (keep-daily) and attributes
// (keep_daily).
func attributeName(apiName string) string { return strings.ReplaceAll(apiName, "-", "_") }
func apiName(attrName string) string      { return strings.ReplaceAll(attrName, "_", "-") }

func hasKey[V any](m map[string]V, k string) bool {
	_, ok := m[k]
	return ok
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
