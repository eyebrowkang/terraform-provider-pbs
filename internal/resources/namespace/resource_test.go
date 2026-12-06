package namespace_test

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

const store = "acc-ns"

// config is a datastore with the given namespaces.
func config(namespaces string) string {
	return fmt.Sprintf(`
resource "pbs_datastore" "test" {
  name = %q
  path = "/datastore/%s"
}
%s
`, store, store, namespaces)
}

const site = `
resource "pbs_namespace" "site" {
  store = pbs_datastore.test.name
  ns    = "site"
}
`

func child(ns string) string {
	return fmt.Sprintf(`
resource "pbs_namespace" "child" {
  store = pbs_datastore.test.name
  ns    = "${pbs_namespace.site.ns}/%s"
}
`, ns)
}

// exists checks that the namespaces exist on PBS.
func exists(t *testing.T, store string, namespaces ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		for _, ns := range namespaces {
			if err := acctest.Client(t).GetNamespace(context.Background(), store, ns); err != nil {
				return err
			}
		}
		return nil
	}
}

// destroyed checks that PBS has none of the state's namespaces.
func destroyed(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "pbs_namespace" {
				continue
			}
			err := acctest.Client(t).GetNamespace(context.Background(), rs.Primary.Attributes["store"], rs.Primary.Attributes["ns"])
			if err == nil {
				return fmt.Errorf("namespace %s still exists", rs.Primary.Attributes["ns"])
			}
			if !errors.Is(err, pbs.ErrNotFound) {
				return err
			}
		}
		return nil
	}
}

func TestAccNamespace(t *testing.T) {
	ctx := context.Background()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             destroyed(t),
		Steps: []resource.TestStep{
			{
				Config: config(site + child("cluster")),
				Check:  exists(t, store, "site", "site/cluster"),
			},
			{
				ResourceName:                         "pbs_namespace.child",
				ImportState:                          true,
				ImportStateId:                        store + "/site/cluster",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "ns",
			},
			{
				// PBS can't rename a namespace.
				Config: config(site + child("other")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("pbs_namespace.child", plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: exists(t, store, "site", "site/other"),
			},
			{
				// A namespace deleted outside Terraform is created again.
				PreConfig: func() {
					if err := acctest.Client(t).DeleteNamespace(ctx, store, "site/other"); err != nil {
						t.Fatal(err)
					}
				},
				Config: config(site + child("other")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("pbs_namespace.child", plancheck.ResourceActionCreate)},
				},
			},
			{
				// A namespace with a child namespace that isn't in the configuration isn't
				// destroyed: PBS would delete the child with it.
				PreConfig: func() {
					if err := acctest.Client(t).CreateNamespace(ctx, store, "site/manual"); err != nil {
						t.Fatal(err)
					}
				},
				Config:      config(""),
				ExpectError: regexp.MustCompile(`namespace site of datastore acc-ns has child namespaces, which would be\s+deleted with it: site/manual`),
			},
			{
				PreConfig: func() {
					if err := acctest.Client(t).DeleteNamespace(ctx, store, "site/manual"); err != nil {
						t.Fatal(err)
					}
				},
				Config: config(""),
			},
		},
	})
}

// A namespace with backups isn't destroyed: PBS refuses. testacc/run.sh makes the backup in
// the namespace backups of the datastore fixture.
func TestAccNamespaceWithBackups(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			acctest.PreCheck(t)
			if err := acctest.Client(t).GetNamespace(context.Background(), "fixture", "backups"); err != nil {
				t.Fatalf("the test server has no namespace backups in the datastore fixture: %v", err)
			}
		},
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
import {
  to = pbs_namespace.backups
  id = "fixture/backups"
}

resource "pbs_namespace" "backups" {
  store = "fixture"
  ns    = "backups"
}
`,
			},
			{
				Config:      `locals {}`,
				ExpectError: regexp.MustCompile(`only\s+partially\s+deleted\s+due\s+to\s+existing\s+groups`),
			},
			{
				// Terraform forgets the namespace, which PBS still has.
				Config: `
removed {
  from = pbs_namespace.backups
  lifecycle {
    destroy = false
  }
}
`,
				Check: exists(t, "fixture", "backups"),
			},
		},
	})
}

func TestAccNamespaceInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// The root namespace always exists.
				Config: `
resource "pbs_namespace" "test" {
  store = "main"
  ns    = ""
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`ns.*string length must be at least 1`),
			},
			{
				Config: `
resource "pbs_namespace" "test" {
  store = "main"
  ns    = "a/b/c/d/e/f/g/h/i"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`ns.*must match`),
			},
			{
				ResourceName:  "pbs_namespace.test",
				Config:        `resource "pbs_namespace" "test" {}`,
				ImportState:   true,
				ImportStateId: "main",
				ExpectError:   regexp.MustCompile(`The import ID is the datastore and the namespace's path`),
			},
		},
	})
}

func TestAccNamespaceExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             destroyed(t),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_namespace/resource.tf"),
			},
			{
				ResourceName:                         "pbs_namespace.cluster",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_namespace"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "ns",
			},
		},
	})
}
