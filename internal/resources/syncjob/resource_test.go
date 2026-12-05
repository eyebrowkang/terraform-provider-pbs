package syncjob_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const address = "pbs_sync_job.test"

var (
	ptr     = acctest.Ptr[int64]
	section = (*pbs.Client).SyncJobs
)

// remote is a remote for the jobs to use. PBS doesn't connect to it when a job is created.
const remote = `
resource "pbs_remote" "test" {
  name        = "acc-sync"
  host        = "pbs.example.com"
  auth_id     = "sync@pbs!main"
  password_wo = "secret"
}
`

func jobConfig(id, attributes string) string {
	return remote + fmt.Sprintf(`
resource "pbs_sync_job" "test" {
  id           = %q
  store        = "main"
  remote_store = "other"
%s
}
`, id, attributes)
}

func TestAccSyncJob(t *testing.T) {
	const id = "acc-sync"
	minimal := jobConfig(id, "")
	// The API can't clear resync-corrupt, so the provider sends false.
	onlyRequired := pbs.SyncJob{ID: id, Store: "main", RemoteStore: "other", ResyncCorrupt: acctest.Ptr(false)}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_sync_job", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("remove_vanished"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("group_filter"), knownvalue.Null()),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("sync_direction"), knownvalue.Null()),
				},
				Check: acctest.Equals(t, section, id, onlyRequired),
			},
			{
				Config: jobConfig(id, `
  ns              = "a/b"
  remote          = pbs_remote.test.name
  remote_ns       = "c"
  owner           = "sync@pbs"
  schedule        = "hourly"
  comment         = "offsite"
  max_depth       = 2
  group_filter    = ["type:vm", "exclude:group:vm/100"]
  transfer_last   = 3
  remove_vanished = true
  encrypted_only  = true
  verified_only   = true
  resync_corrupt  = true
  run_on_mount    = true
  unmount_on_done = true
  rate_in         = "10MiB"
  burst_in        = "1048576"
  rate_out        = "1.5 GB"
  burst_out       = "2gib"
  worker_threads  = 4
`),
				// The state keeps the byte sizes as written; PBS writes them its own way.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("rate_in"), knownvalue.StringExact("10MiB")),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("burst_out"), knownvalue.StringExact("2gib")),
				},
				Check: acctest.Equals(t, section, id, pbs.SyncJob{
					ID: id, Store: "main", NS: acctest.Ptr("a/b"), Remote: acctest.Ptr("acc-sync"), RemoteStore: "other",
					RemoteNS: acctest.Ptr("c"), Owner: acctest.Ptr("sync@pbs"), Schedule: acctest.Ptr("hourly"),
					Comment: acctest.Ptr("offsite"), MaxDepth: ptr(2), GroupFilter: []string{"type:vm", "exclude:group:vm/100"},
					TransferLast: ptr(3), RemoveVanished: acctest.Ptr(true), EncryptedOnly: acctest.Ptr(true),
					VerifiedOnly: acctest.Ptr(true), ResyncCorrupt: acctest.Ptr(true), RunOnMount: acctest.Ptr(true),
					UnmountOnDone: acctest.Ptr(true), RateIn: acctest.Ptr("10 MiB"), BurstIn: acctest.Ptr("1048576 B"),
					RateOut: acctest.Ptr("1.5 GB"), BurstOut: acctest.Ptr("2 GiB"), WorkerThreads: ptr(4),
				}),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check:  acctest.Equals(t, section, id, onlyRequired),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        id,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
			{
				Config: jobConfig(id, `rate_in = "10 MiB"`),
			},
			{
				// Another form of the same byte size is a change in the configuration, but PBS
				// keeps it the same way, and it doesn't show as drift afterwards.
				Config: jobConfig(id, `rate_in = "10mib"`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("rate_in"), knownvalue.StringExact("10mib")),
				},
				Check: acctest.Equals(t, section, id, pbs.SyncJob{
					ID: id, Store: "main", RemoteStore: "other", ResyncCorrupt: acctest.Ptr(false), RateIn: acctest.Ptr("10 MiB"),
				}),
			},
			{
				// A change made outside Terraform is undone.
				PreConfig: func() {
					job := pbs.SyncJob{ID: id, Store: "main", RemoteStore: "changed", GroupFilter: []string{"type:ct"}, RateIn: acctest.Ptr("1 MiB")}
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
				// Another direction replaces the job. A push job doesn't get resync-corrupt.
				Config: jobConfig(id, `
  sync_direction = "push"
  remote         = pbs_remote.test.name
`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: acctest.Equals(t, section, id, pbs.SyncJob{
					ID: id, Store: "main", SyncDirection: acctest.Ptr("push"), Remote: acctest.Ptr("acc-sync"), RemoteStore: "other",
				}),
			},
			{
				// And it can be updated.
				Config: jobConfig(id, `
  sync_direction = "push"
  remote         = pbs_remote.test.name
  comment        = "push"
`),
				Check: acctest.Equals(t, section, id, pbs.SyncJob{
					ID: id, Store: "main", SyncDirection: acctest.Ptr("push"), Remote: acctest.Ptr("acc-sync"), RemoteStore: "other",
					Comment: acctest.Ptr("push"),
				}),
			},
			{
				// A new ID replaces the job.
				Config: jobConfig("acc-sync-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestAccSyncJobInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Checked at plan time.
				Config:      jobConfig("acc-invalid", "group_filter = []"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`group_filter.*list must contain at least 1 elements`),
			},
			{
				// PBS would drop the prefix.
				Config:      jobConfig("acc-invalid", `group_filter = ["include:type:vm"]`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`group_filter.*must start with type:, group: or regex:`),
			},
			{
				Config:      jobConfig("acc-invalid", `rate_in = "10 MIB"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`"10 MIB" isn't a byte size`),
			},
			{
				// Checked by PBS, whose message is kept.
				Config: `
resource "pbs_sync_job" "test" {
  id           = "acc-invalid"
  store        = "main"
  remote_store = "main"
}
`,
				ExpectError: regexp.MustCompile(`source and target datastore can't be\s+the\s+same`),
			},
			{
				Config: jobConfig("acc-invalid", `
  sync_direction = "push"
  remote         = pbs_remote.test.name
  resync_corrupt = true
`),
				ExpectError: regexp.MustCompile(`push jobs do not support\s+resync-corrupt\s+option`),
			},
		},
	})
}

func TestAccSyncJobExample(t *testing.T) {
	vars := config.Variables{"offsite_token_secret": config.StringVariable("secret")}
	example := acctest.Example(t, "resources/pbs_remote/resource.tf") + acctest.Example(t, "resources/pbs_sync_job/resource.tf")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_sync_job", section),
		Steps: []resource.TestStep{
			{
				Config:          example,
				ConfigVariables: vars,
			},
			{
				Config:                               example,
				ConfigVariables:                      vars,
				ResourceName:                         "pbs_sync_job.offsite",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_sync_job"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
		},
	})
}
