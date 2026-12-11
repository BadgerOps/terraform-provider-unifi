package provider

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"unifi": providerserver.NewProtocol6WithError(New("test")()),
}

const (
	defaultSystemTerraformPath = "/usr/bin/terraform"
	missingTerraformMessage    = "HashiCorp Terraform binary not found on PATH or at /usr/bin/terraform. Install HashiCorp Terraform (for example via Nix or tfenv), set TF_ACC_TERRAFORM_PATH, or run `make test-unit` for offline pure Go tests."
)

func TestMain(m *testing.M) {
	flag.Parse()

	if os.Getenv("TF_ACC_TERRAFORM_PATH") == "" {
		if path, ok := resolveTerraformBinary(defaultSystemTerraformPath, exec.LookPath); ok {
			_ = os.Setenv("TF_ACC_TERRAFORM_PATH", path)
		} else if !testing.Short() {
			fmt.Fprintln(os.Stderr, missingTerraformMessage)
		}
	}

	os.Exit(m.Run())
}

func resolveTerraformBinary(systemPath string, lookPath func(string) (string, error)) (string, bool) {
	if path, err := lookPath("terraform"); err == nil && path != "" && isHashiCorpTerraform(path) {
		return path, true
	}

	if systemPath != "" {
		if info, err := os.Stat(systemPath); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 && isHashiCorpTerraform(systemPath) {
			return systemPath, true
		}
	}

	return "", false
}

func isHashiCorpTerraform(binaryPath string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, binaryPath, "version").Output()
	if err != nil {
		return false
	}

	return strings.HasPrefix(strings.TrimSpace(string(out)), "Terraform v")
}

func runProviderUnitTest(t *testing.T, testCase resource.TestCase) {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping Terraform CLI test in -short mode")
	}

	if os.Getenv("TF_ACC_TERRAFORM_PATH") == "" {
		t.Fatalf("%s", missingTerraformMessage)
	}

	resource.UnitTest(t, testCase)
}

func providerConfig(baseURL string) string {
	return fmt.Sprintf(`
provider "unifi" {
  api_url        = %q
  api_key        = "test-key"
  allow_insecure = true
}
`, baseURL)
}

func siteLookupConfig(baseURL string) string {
	return providerConfig(baseURL) + `
data "unifi_site" "main" {
  name = "Default"
}
`
}

func testImportCompositeID(resourceName string, siteID string) resource.ImportStateIdFunc {
	return func(state *tfstate.State) (string, error) {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}

		return fmt.Sprintf("%s/%s", siteID, resourceState.Primary.ID), nil
	}
}

func testImportResourceID(resourceName string) resource.ImportStateIdFunc {
	return func(state *tfstate.State) (string, error) {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}

		return resourceState.Primary.ID, nil
	}
}

func testACLRuleOrderingImportID(siteID string) resource.ImportStateIdFunc {
	return func(_ *tfstate.State) (string, error) {
		return siteID, nil
	}
}

func testFirewallPolicyOrderingImportID(resourceName string, siteID string) resource.ImportStateIdFunc {
	return func(state *tfstate.State) (string, error) {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}

		sourceZoneID := resourceState.Primary.Attributes["source_zone_id"]
		destinationZoneID := resourceState.Primary.Attributes["destination_zone_id"]
		if sourceZoneID == "" || destinationZoneID == "" {
			return "", fmt.Errorf("resource %s is missing zone IDs", resourceName)
		}

		return fmt.Sprintf("%s/%s/%s", siteID, sourceZoneID, destinationZoneID), nil
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func int64Ptr(value int64) *int64 {
	return &value
}

func stringPtr(value string) *string {
	return &value
}

func portNumberMatch(value int64) client.PortMatch {
	return client.PortMatch{
		Type:  "PORT_NUMBER",
		Value: int64Ptr(value),
	}
}

func portNumberTrafficMatch(value int64) client.TrafficMatchingItem {
	return client.TrafficMatchingItem{
		Type:  "PORT_NUMBER",
		Value: value,
	}
}

func portRangeTrafficMatch(start, stop int64) client.TrafficMatchingItem {
	return client.TrafficMatchingItem{
		Type:  "PORT_NUMBER_RANGE",
		Start: start,
		Stop:  stop,
	}
}
