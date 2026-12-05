package verifyjob_test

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

const address = "pbs_verify_job.test"

var (
	ptr     = acctest.Ptr[int64]
	section = (*pbs.Client).VerifyJobs
)

func config(id, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_verify_job" "test" {
  id    = %q
  store = "main"
%s
}
`, id, attributes)
}

func TestAccVerifyJob(t *testing.T) {
	const id = "acc-verify"
	minimal := config(id, "")
	onlyRequired := pbs.VerifyJob{ID: id, Store: "main"}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_verify_job", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("ignore_verified"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("schedule"), knownvalue.Null()),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("read_threads"), knownvalue.Null()),
				},
				Check: acctest.Equals(t, section, id, onlyRequired),
			},
			{
				Config: config(id, `
  schedule        = "sat 05:00"
  comment         = "weekly"
  ignore_verified = false
  outdated_after  = 30
  ns              = "a/b"
  max_depth       = 2
  read_threads    = 2
  verify_threads  = 8
`),
				Check: acctest.Equals(t, section, id, pbs.VerifyJob{
					ID: id, Store: "main", Schedule: acctest.Ptr("sat 05:00"), Comment: acctest.Ptr("weekly"),
					IgnoreVerified: acctest.Ptr(false), OutdatedAfter: ptr(30), NS: acctest.Ptr("a/b"),
					MaxDepth: ptr(2), ReadThreads: ptr(2), VerifyThreads: ptr(8),
				}),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check:  acctest.Equals(t, section, id, onlyRequired),
			},
			{
				// A depth of 0 is a value, not unset. true is the default.
				Config: config(id, `
  max_depth       = 0
  ignore_verified = true
`),
				Check: acctest.Equals(t, section, id, pbs.VerifyJob{
					ID: id, Store: "main", MaxDepth: ptr(0),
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
					job := pbs.VerifyJob{ID: id, Store: "main", Schedule: acctest.Ptr("daily"), IgnoreVerified: acctest.Ptr(false)}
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
				Config: config("acc-verify-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestAccVerifyJobInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Checked at plan time.
				Config:      config("acc-invalid", "verify_threads = 0"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`verify_threads.*value must be between 1 and 32`),
			},
			{
				// Checked by PBS, whose message is kept.
				Config:      config("acc-invalid", `schedule = "bogus"`),
				ExpectError: regexp.MustCompile(`unable to parse calendar event at 'bogus'`),
			},
		},
	})
}

func TestAccVerifyJobExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_verify_job", section),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_verify_job/resource.tf"),
			},
			{
				ResourceName:                         "pbs_verify_job.main",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_verify_job"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
		},
	})
}
