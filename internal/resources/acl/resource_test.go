package acl_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const (
	address = "pbs_acl.test"
	userid  = "acc-acl@pbs"
	tokenid = userid + "!acc"
	store   = "/datastore/acc-acl"
)

// token is a user with a token.
var token = fmt.Sprintf(`
resource "pbs_user" "test" {
  userid = %q
}

resource "pbs_api_token" "test" {
  tokenid = "${pbs_user.test.userid}!acc"
}
`, userid)

// config is the token with an ACL entry with the given attributes.
func config(attributes string) string {
	return token + fmt.Sprintf(`
resource "pbs_acl" "test" {
  auth_id = pbs_api_token.test.tokenid
%s
}
`, attributes)
}

// entry checks that PBS has the entry.
func entry(t *testing.T, want pbs.ACLEntry) resource.TestCheckFunc {
	return func(*terraform.State) error {
		got, err := acctest.Client(t).GetACLEntry(context.Background(), want.Path, want.AuthID, want.Role)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("PBS has %+v, want %+v", got, want)
		}
		return nil
	}
}

// noEntry checks that PBS doesn't have the entry.
func noEntry(t *testing.T, path, authID, role string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		_, err := acctest.Client(t).GetACLEntry(context.Background(), path, authID, role)
		if !errors.Is(err, pbs.ErrNotFound) {
			return fmt.Errorf("the entry %s for %s on %s: err = %w, want it not found", role, authID, path, err)
		}
		return nil
	}
}

func TestAccACL(t *testing.T) {
	ctx := context.Background()
	backup := config(fmt.Sprintf("path = %q\nrole = \"DatastoreBackup\"", store))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.Destroyed(t, "pbs_user", (*pbs.Client).Users),
			noEntry(t, store, tokenid, "DatastoreBackup"),
			noEntry(t, store, tokenid, "DatastoreReader"),
		),
		Steps: []resource.TestStep{
			{
				// propagate is PBS's default, true.
				Config: backup,
				Check:  entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreBackup", Propagate: true}),
			},
			{
				Config: config(fmt.Sprintf("path = %q\nrole = \"DatastoreBackup\"\npropagate = false", store)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreBackup", Propagate: false}),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        store + ":" + tokenid + ":DatastoreBackup",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "auth_id",
			},
			{
				// Removing propagate sets it back to true.
				Config: backup,
				Check:  entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreBackup", Propagate: true}),
			},
			{
				// A new role replaces the entry.
				Config: config(fmt.Sprintf("path = %q\nrole = \"DatastoreReader\"", store)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					noEntry(t, store, tokenid, "DatastoreBackup"),
					entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreReader", Propagate: true}),
				),
			},
			{
				// An entry deleted outside Terraform is created again.
				PreConfig: func() {
					if err := acctest.Client(t).DeleteACLEntry(ctx, store, tokenid, "DatastoreReader"); err != nil {
						t.Fatal(err)
					}
				},
				Config: config(fmt.Sprintf("path = %q\nrole = \"DatastoreReader\"", store)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)},
				},
				Check: entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreReader", Propagate: true}),
			},
			{
				// PBS deletes a token's entries with the token: both are created again.
				PreConfig: func() {
					if err := acctest.Client(t).Tokens(userid).Delete(ctx, "acc"); err != nil {
						t.Fatal(err)
					}
				},
				Config: config(fmt.Sprintf("path = %q\nrole = \"DatastoreReader\"", store)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("pbs_api_token.test", plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
					},
				},
				Check: entry(t, pbs.ACLEntry{Path: store, AuthID: tokenid, Role: "DatastoreReader", Propagate: true}),
			},
			{
				// Destroying the entry deletes it.
				Config: token,
				Check:  noEntry(t, store, tokenid, "DatastoreReader"),
			},
		},
	})
}

func TestAccACLInvalid(t *testing.T) {
	entry := func(path, authID, role string) string {
		return fmt.Sprintf(`
resource "pbs_acl" "test" {
  path    = %q
  auth_id = %q
  role    = %q
}
`, path, authID, role)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      entry("datastore/main", "acc-acl@pbs", "Audit"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`path.*must match`),
			},
			{
				// A group isn't supported.
				Config:      entry("/", "admins", "Audit"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`auth_id.*must match`),
			},
			{
				Config:      entry("/", "acc-acl@pbs", "Superuser"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`role.*value must be one of`),
			},
			{
				Config:      entry("/", "acc-missing@pbs", "Audit"),
				ExpectError: regexp.MustCompile(`no such user`),
			},
			{
				Config:        entry("/", "acc-acl@pbs", "Audit"),
				ResourceName:  "pbs_acl.test",
				ImportState:   true,
				ImportStateId: "/:acc-acl@pbs",
				ExpectError:   regexp.MustCompile(`Invalid import ID`),
			},
		},
	})
}

func TestAccACLExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_user", (*pbs.Client).Users),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_acl/resource.tf"),
			},
			{
				ResourceName:                         "pbs_acl.backup",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_acl"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "auth_id",
			},
		},
	})
}
