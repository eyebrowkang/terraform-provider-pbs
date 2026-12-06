package user_test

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

const address = "pbs_user.test"

var section = (*pbs.Client).Users

func config(userid, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_user" "test" {
  userid = %q
%s
}
`, userid, attributes)
}

func TestAccUser(t *testing.T) {
	const userid = "acc-user@pbs"
	minimal := config(userid, "")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_user", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("enable"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("expire"), knownvalue.Int64Exact(0)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("comment"), knownvalue.Null()),
				},
				Check: acctest.Equals(t, section, userid, pbs.User{UserID: userid}),
			},
			{
				Config: config(userid, `
  comment   = "PVE cluster"
  enable    = false
  expire    = 4102444800
  firstname = "Proxmox"
  lastname  = "VE"
  email     = "pve@example.com"
`),
				Check: acctest.Equals(t, section, userid, pbs.User{
					UserID: userid, Comment: acctest.Ptr("PVE cluster"), Enable: acctest.Ptr(false),
					Expire: acctest.Ptr[int64](4102444800), Firstname: acctest.Ptr("Proxmox"),
					Lastname: acctest.Ptr("VE"), Email: acctest.Ptr("pve@example.com"),
				}),
			},
			{
				// Removing the attributes clears them on PBS, enable and expire by writing
				// their defaults.
				Config: minimal,
				Check:  acctest.Equals(t, section, userid, pbs.User{UserID: userid}),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        userid,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "userid",
			},
			{
				// A change made outside Terraform is undone.
				PreConfig: func() {
					u := pbs.User{UserID: userid, Enable: acctest.Ptr(false), Comment: acctest.Ptr("changed")}
					if err := section(acctest.Client(t)).Update(context.Background(), userid, u); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: acctest.Equals(t, section, userid, pbs.User{UserID: userid}),
			},
			{
				// A user deleted outside Terraform is created again.
				PreConfig: func() {
					if err := section(acctest.Client(t)).Delete(context.Background(), userid); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)},
				},
			},
			{
				// A new user ID replaces the user.
				Config: config("acc-user-renamed@pbs", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestAccUserInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// A token isn't a user.
				Config:      config("acc-user@pbs!token", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`userid.*must match`),
			},
			{
				Config:      config("acc-user@pbs", "expire = -1"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`expire.*value must be at least 0`),
			},
			{
				Config:      config("acc-user@pbs", `firstname = "P"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`firstname.*string length must be between 2 and 64`),
			},
			{
				// Checked by PBS, whose message is kept.
				Config:      config("acc-user@nowhere", ""),
				ExpectError: regexp.MustCompile(`unknown realm`),
			},
		},
	})
}

func TestAccUserExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_user", section),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_user/resource.tf"),
			},
			{
				ResourceName:                         "pbs_user.pve",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_user"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "userid",
			},
		},
	})
}
