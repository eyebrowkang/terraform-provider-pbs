package prunejob_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const address = "pbs_prune_job.test"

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

const allAttributes = `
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
`

func ptr[T any](v T) *T { return &v }

// onPBS checks the job as PBS has it.
func onPBS(t *testing.T, id string, check func(pbs.PruneJob) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		job, err := acctest.Client(t).PruneJobs().Get(context.Background(), id)
		if err != nil {
			return err
		}
		return check(job)
	}
}

func checkDestroyed(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "pbs_prune_job" {
				continue
			}
			_, err := acctest.Client(t).PruneJobs().Get(context.Background(), rs.Primary.ID)
			if err == nil {
				return fmt.Errorf("prune job %s still exists", rs.Primary.ID)
			}
			if !errors.Is(err, pbs.ErrNotFound) {
				return err
			}
		}
		return nil
	}
}

func TestAccPruneJob(t *testing.T) {
	const id = "acc-prune"
	minimal := config(id, "")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDestroyed(t),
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
				Config: config(id, allAttributes),
				Check: onPBS(t, id, func(j pbs.PruneJob) error {
					want := pbs.PruneJob{
						ID: id, Store: "main", Schedule: "daily", Comment: ptr("every day"), Disable: ptr(true),
						NS: ptr("a/b"), MaxDepth: ptr(int64(2)), KeepLast: ptr(int64(1)), KeepHourly: ptr(int64(2)),
						KeepDaily: ptr(int64(3)), KeepWeekly: ptr(int64(4)), KeepMonthly: ptr(int64(5)),
						KeepYearly: ptr(int64(6)),
					}
					return diff(want, j)
				}),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check: onPBS(t, id, func(j pbs.PruneJob) error {
					return diff(pbs.PruneJob{ID: id, Store: "main", Schedule: "daily"}, j)
				}),
			},
			{
				// An empty comment and a depth of 0 are values, not unset. false is the default.
				Config: config(id, `
  comment   = ""
  max_depth = 0
  disable   = false
`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("comment"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("max_depth"), knownvalue.Int64Exact(0)),
				},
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
					job := pbs.PruneJob{ID: id, Store: "main", Schedule: "weekly", Comment: ptr("changed")}
					if err := acctest.Client(t).PruneJobs().Update(context.Background(), id, job); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: onPBS(t, id, func(j pbs.PruneJob) error {
					return diff(pbs.PruneJob{ID: id, Store: "main", Schedule: "daily"}, j)
				}),
			},
			{
				// A job deleted outside Terraform is created again.
				PreConfig: func() {
					if err := acctest.Client(t).PruneJobs().Delete(context.Background(), id); err != nil {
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
				// Checked by PBS, whose message is kept.
				Config:      `resource "pbs_prune_job" "test" {` + "\n" + `id = "acc-invalid"` + "\n" + `store = "main"` + "\n" + `schedule = "bogus"` + "\n}",
				ExpectError: regexp.MustCompile(`unable to parse calendar event at 'bogus'`),
			},
		},
	})
}

func TestAccPruneJobExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDestroyed(t),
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

// diff compares the job on PBS with the expected one.
func diff(want, got pbs.PruneJob) error {
	if d := cmp.Diff(want, got); d != "" {
		return fmt.Errorf("prune job on PBS (-want +got):\n%s", d)
	}
	return nil
}
