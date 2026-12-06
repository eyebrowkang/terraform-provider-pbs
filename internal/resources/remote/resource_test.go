package remote_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const address = "pbs_remote.test"

var section = (*pbs.Client).Remotes

func remoteConfig(name, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_remote" "test" {
  name        = %q
  host        = "pbs.example.com"
  auth_id     = "sync@pbs!main"
  password_wo = "secret"
%s
}
`, name, attributes)
}

func TestAccRemote(t *testing.T) {
	const name = "acc-remote"
	minimal := remoteConfig(name, "")
	onlyRequired := pbs.Remote{Name: name, Host: "pbs.example.com", AuthID: "sync@pbs!main"}
	fingerprint := strings.Repeat("ab:", 31) + "AB"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_remote", section),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("password_wo"), knownvalue.Null()),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("use_node_proxy"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("port"), knownvalue.Null()),
				},
				Check: acctest.Equals(t, section, name, onlyRequired),
			},
			{
				Config: fmt.Sprintf(`
resource "pbs_remote" "test" {
  name                = %q
  host                = "2001:db8::1"
  port                = 8008
  auth_id             = "sync@pbs"
  password_wo         = "secret"
  password_wo_version = 1
  fingerprint         = %q
  comment             = "offsite"
  use_node_proxy      = true
}
`, name, fingerprint),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("password_wo_version"), knownvalue.Int64Exact(1)),
				},
				Check: acctest.Equals(t, section, name, pbs.Remote{
					Name: name, Host: "2001:db8::1", Port: acctest.Ptr[int64](8008), AuthID: "sync@pbs",
					Fingerprint: acctest.Ptr(fingerprint), Comment: acctest.Ptr("offsite"), UseNodeProxy: acctest.Ptr(true),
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
					r := pbs.Remote{Name: name, Host: "changed.example.com", AuthID: "sync@pbs!main", Comment: acctest.Ptr("changed")}
					if err := section(acctest.Client(t)).Update(context.Background(), name, r); err != nil {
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
				// A remote deleted outside Terraform is created again.
				PreConfig: func() {
					if err := section(acctest.Client(t)).Delete(context.Background(), name); err != nil {
						t.Fatal(err)
					}
				},
				Config: minimal,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate)},
				},
			},
			{
				// A new name replaces the remote.
				Config: remoteConfig("acc-remote-renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

// TestAccRemotePassword checks the password by logging in: the remote is the PBS under test,
// and the password is the test's API token secret.
func TestAccRemotePassword(t *testing.T) {
	const name = "acc-remote-self"
	authID, secret, _ := strings.Cut(os.Getenv("PBS_API_TOKEN"), ":")
	self := func(password string, version int) config.Variables {
		return config.Variables{
			"auth_id":          config.StringVariable(authID),
			"password":         config.StringVariable(password),
			"password_version": config.IntegerVariable(version),
			"fingerprint":      config.StringVariable(os.Getenv("PBS_FINGERPRINT")),
		}
	}
	const cfg = `
variable "auth_id" {}
variable "password" {
  sensitive = true
  ephemeral = true
}
variable "password_version" {}
variable "fingerprint" {}

resource "pbs_remote" "test" {
  name                = "acc-remote-self"
  host                = "127.0.0.1"
  auth_id             = var.auth_id
  password_wo         = var.password
  password_wo_version = var.password_version
  fingerprint         = var.fingerprint
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_remote", section),
		Steps: []resource.TestStep{
			{
				Config:          cfg,
				ConfigVariables: self(secret, 1),
				Check:           logsIn(t, name, true),
			},
			{
				// A new password without a new version isn't a change.
				Config:          cfg,
				ConfigVariables: self("wrong", 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: logsIn(t, name, true),
			},
			{
				// A new version sends it.
				Config:          cfg,
				ConfigVariables: self("wrong", 2),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: logsIn(t, name, false),
			},
			{
				Config:          cfg,
				ConfigVariables: self(secret, 3),
				Check:           logsIn(t, name, true),
			},
		},
	})
}

// logsIn checks whether the remote can log in, by listing its datastores.
func logsIn(t *testing.T, name string, want bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		_, err := acctest.Client(t).ScanRemote(context.Background(), name)
		switch {
		case want && err != nil:
			return fmt.Errorf("remote %s can't log in: %w", name, err)
		case !want && err == nil:
			return fmt.Errorf("remote %s logs in with a wrong password", name)
		case !want && !strings.Contains(err.Error(), "authentication failed"):
			return fmt.Errorf("remote %s: %w, want an authentication error", name, err)
		}
		return nil
	}
}

func TestAccRemoteInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      strings.Replace(remoteConfig("acc-invalid", ""), "pbs.example.com", "pbs_example.com", 1),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`host.*value must match regular expression`),
			},
			{
				Config:      remoteConfig("acc-invalid", `fingerprint = "ab:cd"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`fingerprint.*value must match regular expression`),
			},
			{
				Config:      strings.Replace(remoteConfig("acc-invalid", ""), `"sync@pbs!main"`, `"sync"`, 1),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`auth_id.*value must match regular expression`),
			},
		},
	})
}

func TestAccRemoteExample(t *testing.T) {
	vars := config.Variables{"offsite_token_secret": config.StringVariable("secret")}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_remote", section),
		Steps: []resource.TestStep{
			{
				Config:          acctest.Example(t, "resources/pbs_remote/resource.tf"),
				ConfigVariables: vars,
			},
			{
				Config:                               acctest.Example(t, "resources/pbs_remote/resource.tf"),
				ConfigVariables:                      vars,
				ResourceName:                         "pbs_remote.offsite",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_remote"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
				// PBS doesn't know the version, which only the configuration sets.
				ImportStateVerifyIgnore: []string{"password_wo_version"},
			},
		},
	})
}
