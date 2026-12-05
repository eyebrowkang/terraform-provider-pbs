package prunejob_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const address = "pbs_prune_job.test"

var (
	ptr     = acctest.Ptr[int64]
	section = (*pbs.Client).PruneJobs
)

func config(id, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_prune_job" "test" {
  id       = %q
  store    = "main"
  schedule = "daily"
%s
}
`, id, attributes)
}

func TestAccPruneJob(t *testing.T) {
	const id = "acc-prune"
	minimal := config(id, "")
	onlyRequired := pbs.PruneJob{ID: id, Store: "main", Schedule: "daily"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_prune_job", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("disable"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("comment"), knownvalue.Null()),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("keep_last"), knownvalue.Null()),
				},
			},
			{
				Config: config(id, `
  comment      = "every day"
  disable      = true
  ns           = "a/b"
  max_depth    = 2
  keep_last    = 1
  keep_hourly  = 2
  keep_daily   = 3
  keep_weekly  = 4
  keep_monthly = 5
  keep_yearly  = 6
`),
				Check: acctest.Equals(t, section, id, pbs.PruneJob{
					ID: id, Store: "main", Schedule: "daily", Comment: acctest.Ptr("every day"),
					Disable: acctest.Ptr(true), NS: acctest.Ptr("a/b"), MaxDepth: ptr(2), KeepLast: ptr(1),
					KeepHourly: ptr(2), KeepDaily: ptr(3), KeepWeekly: ptr(4), KeepMonthly: ptr(5), KeepYearly: ptr(6),
				}),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check:  acctest.Equals(t, section, id, onlyRequired),
			},
			{
				// A depth of 0 is a value, not unset. false is the default.
				Config: config(id, `
  max_depth = 0
  disable   = false
`),
				Check: acctest.Equals(t, section, id, pbs.PruneJob{
					ID: id, Store: "main", Schedule: "daily", MaxDepth: ptr(0),
				}),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        id,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
			{
				// A change made outside Terraform is undone.
				PreConfig: func() {
					job := pbs.PruneJob{ID: id, Store: "main", Schedule: "weekly", Comment: acctest.Ptr("changed")}
					if err := section(acctest.Client(t)).Update(context.Background(), id, job); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: acctest.Equals(t, section, id, onlyRequired),
			},
			{
				// A job deleted outside Terraform is created again.
				PreConfig: func() {
					if err := section(acctest.Client(t)).Delete(context.Background(), id); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)},
				},
			},
			{
				// A new ID replaces the job.
				Config: config("acc-prune-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestAccPruneJobInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Checked at plan time.
				Config:      config("acc-invalid", "keep_last = 0"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`keep_last.*value must be at least 1`),
			},
			{
				// The root namespace is ns left unset.
				Config:      config("acc-invalid", `ns = ""`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`ns.*string length must be at least 1`),
			},
			{
				// PBS would trim it on update.
				Config:      config("acc-invalid", `comment = " every day"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`comment.*must not be empty or start or end with whitespace`),
			},
			{
				// Checked by PBS, whose message is kept.
				Config: `
resource "pbs_prune_job" "test" {
  id       = "acc-invalid"
  store    = "main"
  schedule = "bogus"
}
`,
				ExpectError: regexp.MustCompile(`unable to parse calendar event at 'bogus'`),
			},
		},
	})
}

func TestAccPruneJobExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_prune_job", section),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_prune_job/resource.tf"),
			},
			{
				ResourceName:                         "pbs_prune_job.main",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_prune_job"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
		},
	})
}
