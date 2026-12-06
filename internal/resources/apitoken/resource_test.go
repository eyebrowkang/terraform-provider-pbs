package apitoken_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/acctest"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
)

const (
	address = "pbs_api_token.test"
	userid  = "acc-token@pbs"
	tokenid = userid + "!acc"
)

func tokens(c *pbs.Client) pbs.Section[pbs.Token] { return c.Tokens(userid) }

func config(name, attributes string) string {
	return fmt.Sprintf(`
resource "pbs_user" "test" {
  userid = %q
}

resource "pbs_api_token" "test" {
  tokenid = "${pbs_user.test.userid}!%s"
%s
}
`, userid, name, attributes)
}

// login logs in with the token and the given secret.
func login(secret string) error {
	c, err := pbs.New(pbs.Config{
		Endpoint:    os.Getenv("PBS_ENDPOINT"),
		APIToken:    tokenid + ":" + secret,
		Fingerprint: os.Getenv("PBS_FINGERPRINT"),
	})
	if err != nil {
		return err
	}
	_, err = c.Version(context.Background())
	return err
}

// secret checks that the state's secret logs in, and stores it in *got.
func secret(got *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		*got = s.RootModule().Resources[address].Primary.Attributes["secret"]
		if *got == "" {
			return fmt.Errorf("no secret in the state")
		}
		return login(*got)
	}
}

func TestAccAPIToken(t *testing.T) {
	ctx := context.Background()
	minimal := config("acc", "")
	var first, second, third string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_user", (*pbs.Client).Users),
		Steps: []resource.TestStep{
			{
				Config: minimal,
				Check: resource.ComposeAggregateTestCheckFunc(
					acctest.Equals(t, tokens, "acc", pbs.Token{}),
					secret(&first),
				),
			},
			{
				// The secret stays.
				Config: config("acc", `
  comment = "PVE cluster"
  enable  = false
  expire  = 4102444800
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					acctest.Equals(t, tokens, "acc", pbs.Token{
						Comment: acctest.Ptr("PVE cluster"), Enable: acctest.Ptr(false), Expire: acctest.Ptr[int64](4102444800),
					}),
					resource.TestCheckResourceAttrPtr(address, "secret", &first),
				),
			},
			{
				// Removing the attributes clears them on PBS.
				Config: minimal,
				Check: resource.ComposeAggregateTestCheckFunc(
					acctest.Equals(t, tokens, "acc", pbs.Token{}),
					resource.TestCheckResourceAttrPtr(address, "secret", &first),
				),
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        tokenid,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "tokenid",
				ImportStateVerifyIgnore:              []string{"secret"},
			},
			{
				// A new version gives the token a new secret, in place. The old one stops working.
				Config: config("acc", "secret_version = 1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("secret")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					secret(&second),
					func(*terraform.State) error {
						if second == first {
							return fmt.Errorf("the secret didn't change")
						}
						if login(first) == nil {
							return fmt.Errorf("the old secret still works")
						}
						return nil
					},
				),
			},
			{
				// A change made outside Terraform is undone; the secret stays.
				PreConfig: func() {
					tok := pbs.Token{Enable: acctest.Ptr(false), Comment: acctest.Ptr("changed")}
					if err := tokens(acctest.Client(t)).Update(ctx, "acc", tok); err != nil {
						t.Fatal(err)
					}
				},
				Config: config("acc", "secret_version = 1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					acctest.Equals(t, tokens, "acc", pbs.Token{}),
					resource.TestCheckResourceAttrPtr(address, "secret", &second),
				),
			},
			{
				// Deleting the user deletes its tokens: both are created again.
				PreConfig: func() {
					if err := acctest.Client(t).Users().Delete(ctx, userid); err != nil {
						t.Fatal(err)
					}
				},
				Config: config("acc", "secret_version = 1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("pbs_user.test", plancheck.ResourceActionCreate),
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
					},
				},
				Check: secret(&third),
			},
			{
				// A new name replaces the token.
				Config: config("acc-renamed", "secret_version = 1"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestAccAPITokenInvalid(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				// A user isn't a token.
				Config: `
resource "pbs_api_token" "test" {
  tokenid = "acc-token@pbs"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`tokenid.*must match`),
			},
		},
	})
}

func TestAccAPITokenExample(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             acctest.Destroyed(t, "pbs_user", (*pbs.Client).Users),
		Steps: []resource.TestStep{
			{
				Config: acctest.Example(t, "resources/pbs_api_token/resource.tf"),
			},
			{
				ResourceName:                         "pbs_api_token.backup",
				ImportState:                          true,
				ImportStateId:                        acctest.ExampleImportID(t, "pbs_api_token"),
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "tokenid",
				ImportStateVerifyIgnore:              []string{"secret", "secret_version"},
			},
		},
	})
}
