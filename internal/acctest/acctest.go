// Package acctest holds what the acceptance tests share. They run against the PBS that the
// PBS_* environment variables name, and only when TF_ACC is set: testacc/run.sh sets both.
package acctest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/eyebrowkang/terraform-provider-pbs/internal/pbs"
	"github.com/eyebrowkang/terraform-provider-pbs/internal/provider"
)

// ProviderFactories serve the provider to Terraform.
var ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"pbs": providerserver.NewProtocol6WithError(provider.New("test")()),
}

var envVars = []string{"PBS_ENDPOINT", "PBS_API_TOKEN", "PBS_FINGERPRINT"}

// PreCheck fails the test unless the PBS_* environment variables are set.
func PreCheck(t *testing.T) {
	t.Helper()
	for _, env := range envVars {
		if os.Getenv(env) == "" {
			t.Fatalf("%s isn't set: run the acceptance tests with testacc/run.sh", env)
		}
	}
}

// Client returns a client for the PBS under test, to check or change its state directly.
func Client(t *testing.T) *pbs.Client {
	t.Helper()
	c, err := pbs.New(pbs.Config{
		Endpoint:    os.Getenv("PBS_ENDPOINT"),
		APIToken:    os.Getenv("PBS_API_TOKEN"),
		Fingerprint: os.Getenv("PBS_FINGERPRINT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Example returns a file under examples/, such as "resources/pbs_prune_job/resource.tf".
// The examples in the documentation run in the tests.
func Example(t *testing.T, name string) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "examples", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ExampleImportID returns the import ID in a resource's import.sh example: the last word of
// its terraform import command.
func ExampleImportID(t *testing.T, resourceType string) string {
	t.Helper()
	for line := range strings.Lines(Example(t, "resources/"+resourceType+"/import.sh")) {
		if fields := strings.Fields(line); len(fields) == 4 && fields[0] == "terraform" && fields[1] == "import" {
			return fields[3]
		}
	}
	t.Fatalf("no terraform import command in the import.sh of %s", resourceType)
	return ""
}

// Equals checks that the object with the given ID is want on PBS.
func Equals[T any](t *testing.T, section func(*pbs.Client) pbs.Section[T], id string, want T) resource.TestCheckFunc {
	return func(*terraform.State) error {
		got, err := section(Client(t)).Get(context.Background(), id)
		if err != nil {
			return err
		}
		if d := cmp.Diff(want, got); d != "" {
			return fmt.Errorf("%s on PBS (-want +got):\n%s", id, d)
		}
		return nil
	}
}

// Destroyed checks that PBS has none of the state's resources of the given type.
func Destroyed[T any](t *testing.T, resourceType string, section func(*pbs.Client) pbs.Section[T]) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != resourceType {
				continue
			}
			_, err := section(Client(t)).Get(context.Background(), rs.Primary.ID)
			if err == nil {
				return fmt.Errorf("%s %s still exists", resourceType, rs.Primary.ID)
			}
			if !errors.Is(err, pbs.ErrNotFound) {
				return err
			}
		}
		return nil
	}
}

// Ptr returns a pointer to v, for the optional fields of the client's types.
func Ptr[T any](v T) *T { return &v }
