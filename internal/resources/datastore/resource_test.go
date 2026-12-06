package datastore_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const address = "pbs_datastore.test"

var section = (*pbs.Client).Datastores

func config(name, path, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_datastore" "test" {
  name = %q
  path = %q
%s
}
`, name, path, attributes)
}

func TestAccDatastore(t *testing.T) {
	const name, path = "acc-store", "/datastore/acc-store"
	minimal := config(name, path, "")
	onlyRequired := pbs.Datastore{Name: name, Path: path}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_datastore", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("verify_new"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("reuse_datastore"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("comment"), knownvalue.Null()),
				},
				Check: acctest.Equals(t, section, name, onlyRequired),
			},
			{
				Config: config(name, path, `
  comment     = "first line\nsecond line"
  gc_schedule = "daily"
  verify_new  = true
`),
				Check: acctest.Equals(t, section, name, pbs.Datastore{
					Name: name, Path: path, Comment: acctest.Ptr("first line\nsecond line"),
					GCSchedule: acctest.Ptr("daily"), VerifyNew: acctest.Ptr(true),
				}),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check:  acctest.Equals(t, section, name, onlyRequired),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        name,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			{
				// A change made outside Terraform is undone.
				PreConfig: func() {
					d := pbs.Datastore{Name: name, GCSchedule: acctest.Ptr("weekly"), Comment: acctest.Ptr("changed")}
					if err := section(acctest.Client(t)).Update(context.Background(), name, d); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: acctest.Equals(t, section, name, onlyRequired),
			},
			{
				// Deleting the datastore keeps its data, so PBS refuses to create it again in
				// the same directory. The task's error is reported.
				PreConfig: func() {
					if err := acctest.Client(t).DeleteDatastore(context.Background(), name); err != nil {
						t.Fatal(err)
					}
				},
				Config:      minimal,
				ExpectError: regexp.MustCompile(`task\s+UPID:\S+\s+failed:(?s:.*)EEXIST(?s:.*)End of its log:`),
			},
			{
				// reuse_datastore takes the data back.
				Config: config(name, path, "reuse_datastore = true"),
				Check:  acctest.Equals(t, section, name, onlyRequired),
			},
			{
				// A new name replaces the datastore: the old one's configuration is removed, and
				// the new one takes over its data.
				Config: config("acc-store-renamed", path, "reuse_datastore = true"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: acctest.Equals(t, section, "acc-store-renamed", pbs.Datastore{Name: "acc-store-renamed", Path: path}),
			},
			{
				// Removing reuse_datastore afterwards changes nothing.
				Config: config("acc-store-renamed", path, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// Setting it to false is a change in the state only.
				Config: config("acc-store-renamed", path, "reuse_datastore = false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: acctest.Equals(t, section, "acc-store-renamed", pbs.Datastore{Name: "acc-store-renamed", Path: path}),
			},
		},
	})
}

// Destroying a datastore keeps the jobs that refer to it.
func TestAccDatastoreKeepsJobs(t *testing.T) {
	const store = "acc-store-jobs"
	job := `
resource "pbs_prune_job" "test" {
  id       = "acc-store-jobs"
  store    = "acc-store-jobs"
  schedule = "daily"
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(store, "/datastore/"+store, "") + job,
			},
			{
				Config: job,
				Check: func(*terraform.State) error {
					_, err := acctest.Client(t).PruneJobs().Get(context.Background(), "acc-store-jobs")
					return err
				},
			},
		},
	})
}

func TestAccDatastoreInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config("acc-invalid", "", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`path.*string length must be between 1 and 4096`),
			},
			{
				// PBS would trim it on update.
				Config:      config("acc-invalid", "/datastore/acc-invalid", `comment = "text\n"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`comment.*must not be empty or start or end with whitespace`),
			},
			{
				// Checked by PBS, whose message is kept.
				Config:      config("acc-invalid", "/datastore/acc-invalid", `gc_schedule = "bogus"`),
				ExpectError: regexp.MustCompile(`unable to parse calendar event at 'bogus'`),
			},
			{
				Config:      config("acc-invalid", "relative", ""),
				ExpectError: regexp.MustCompile(`absolute`),
			},
		},
	})
}

func TestAccDatastoreExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_datastore", section),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_datastore/resource.tf"),
			},
			{
				ResourceName:                         "pbs_datastore.main",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_datastore"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
		},
	})
}
