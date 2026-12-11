package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

type liveAcceptanceConfig struct {
	APIURL        string
	APIKey        string
	AllowInsecure bool
	// TLSCertSHA256 pins the controller's certificate (tls_certificate_sha256),
	// for a self-signed controller without allow_insecure.
	TLSCertSHA256 string
	SiteID        string
	SiteName      string
	NamePrefix    string
}

func requireLiveAcceptanceConfig(t *testing.T) liveAcceptanceConfig {
	t.Helper()

	if os.Getenv("TF_ACC") == "" {
		t.Skip("set TF_ACC=1 to run live acceptance tests")
	}

	config := liveAcceptanceConfig{
		APIURL:        strings.TrimSpace(os.Getenv("UNIFI_API_URL")),
		APIKey:        strings.TrimSpace(os.Getenv("UNIFI_API_KEY")),
		SiteID:        strings.TrimSpace(os.Getenv("UNIFI_TEST_SITE_ID")),
		SiteName:      strings.TrimSpace(os.Getenv("UNIFI_TEST_SITE_NAME")),
		NamePrefix:    strings.TrimSpace(os.Getenv("UNIFI_TEST_NAME_PREFIX")),
		AllowInsecure: parseEnvBool("UNIFI_ALLOW_INSECURE"),
		TLSCertSHA256: strings.TrimSpace(os.Getenv("UNIFI_TLS_CERTIFICATE_SHA256")),
	}

	if config.APIURL == "" {
		t.Fatal("UNIFI_API_URL must be set for live acceptance tests")
	}
	if config.APIKey == "" {
		t.Fatal("UNIFI_API_KEY must be set for live acceptance tests")
	}

	selectorCount := 0
	if config.SiteID != "" {
		selectorCount++
	}
	if config.SiteName != "" {
		selectorCount++
	}
	if selectorCount != 1 {
		t.Fatal("set exactly one of UNIFI_TEST_SITE_ID or UNIFI_TEST_SITE_NAME for live acceptance tests")
	}

	if config.NamePrefix == "" {
		config.NamePrefix = "acctest-"
	}

	return config
}

func parseEnvBool(key string) bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch value {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func requireWifiPassphrase(t *testing.T) string {
	t.Helper()

	passphrase := strings.TrimSpace(os.Getenv("UNIFI_TEST_WIFI_PASSPHRASE"))
	if passphrase == "" {
		t.Skip("set UNIFI_TEST_WIFI_PASSPHRASE to run live WiFi broadcast acceptance tests")
	}

	return passphrase
}

func liveProviderConfig(config liveAcceptanceConfig) string {
	return fmt.Sprintf(`
provider "unifi" {
  api_url                 = %q
  api_key                 = %q
  allow_insecure          = %t
  tls_certificate_sha256  = %s
  # Controllers often stop serving the Network API for minutes while APs
  # reprovision after WiFi changes; keep live acceptance above that window.
  request_timeout_seconds = 300
}
`, config.APIURL, config.APIKey, config.AllowInsecure, liveOptionalString(config.TLSCertSHA256))
}

// liveOptionalString is a quoted HCL string, or null when empty.
func liveOptionalString(value string) string {
	if value == "" {
		return "null"
	}
	return fmt.Sprintf("%q", value)
}

func liveSiteLookupDataSource(config liveAcceptanceConfig) string {
	switch {
	case config.SiteID != "":
		return fmt.Sprintf(`
data "unifi_site" "target" {
  id = %q
}
`, config.SiteID)
	default:
		return fmt.Sprintf(`
data "unifi_site" "target" {
  name = %q
}
`, config.SiteName)
	}
}

func liveNetworkResourceConfig(config liveAcceptanceConfig, name string, vlanID int64) string {
	return liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "test" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}
`, name, vlanID)
}

func liveAcceptanceName(config liveAcceptanceConfig, suffix string) string {
	token := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 36)
	name := fmt.Sprintf("%s%s-%s", config.NamePrefix, suffix, token)
	if len(name) <= 32 {
		return name
	}

	excess := len(name) - 32
	if excess >= len(config.NamePrefix) {
		return name[len(name)-32:]
	}

	return fmt.Sprintf("%s%s-%s", config.NamePrefix[:len(config.NamePrefix)-excess], suffix, token)
}

func liveAcceptanceVLAN() int64 {
	return 2000 + time.Now().UnixNano()%1000
}

func liveImportCompositeID(resourceName string) resource.ImportStateIdFunc {
	return func(state *tfstate.State) (string, error) {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("resource %s not found in state", resourceName)
		}

		siteID := state.RootModule().Resources["data.unifi_site.target"].Primary.ID
		if siteID == "" {
			return "", fmt.Errorf("site lookup data source missing from state")
		}

		return fmt.Sprintf("%s/%s", siteID, resourceState.Primary.ID), nil
	}
}

func liveCheckDestroyWifiBroadcast(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok || resourceState.Primary.ID == "" {
			return nil
		}

		siteState, ok := state.RootModule().Resources["data.unifi_site.target"]
		if !ok || siteState.Primary.ID == "" {
			return fmt.Errorf("site lookup data source missing from state during destroy check")
		}

		apiClient, err := newLiveDestroyCheckClient(config)
		if err != nil {
			return err
		}

		_, err = apiClient.GetWifiBroadcast(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify wifi broadcast destroy: %w", err)
		}

		return fmt.Errorf("wifi broadcast %s still exists", resourceState.Primary.ID)
	}
}

func newLiveDestroyCheckClient(config liveAcceptanceConfig) (*client.Client, error) {
	apiClient, err := client.New(client.Config{
		BaseURL:              config.APIURL,
		APIKey:               config.APIKey,
		AllowInsecure:        config.AllowInsecure,
		TLSCertificateSHA256: config.TLSCertSHA256,
		UserAgent:            "terraform-provider-unifi/testacc",
	})
	if err != nil {
		return nil, fmt.Errorf("build client for destroy check: %w", err)
	}

	return apiClient, nil
}

func requireRadiusProfile(t *testing.T, config liveAcceptanceConfig) client.RadiusProfile {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	profiles, err := apiClient.ListRadiusProfiles(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list radius profiles: %v", err)
	}
	if len(profiles) == 0 {
		t.Skip("no RADIUS profiles found in the target site")
	}

	return profiles[0]
}

func requireDeviceTag(t *testing.T, config liveAcceptanceConfig) client.DeviceTag {
	return requireDeviceTags(t, config, 1)[0]
}

func requireDeviceTags(t *testing.T, config liveAcceptanceConfig, minimum int) []client.DeviceTag {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	tags, err := apiClient.ListDeviceTags(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list device tags: %v", err)
	}
	if len(tags) == 0 {
		t.Skip("no device tags found in the target site")
	}
	if len(tags) < minimum {
		t.Skipf("need at least %d device tags in the target site", minimum)
	}

	return tags
}

func requireWAN(t *testing.T, config liveAcceptanceConfig) client.WAN {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	wans, err := apiClient.ListWANs(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list wans: %v", err)
	}
	if len(wans) == 0 {
		t.Skip("no WANs found in the target site")
	}

	return wans[0]
}

func requireDeviceWithFeature(t *testing.T, config liveAcceptanceConfig, feature string) client.Device {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	devices, err := apiClient.ListDevices(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list devices: %v", err)
	}

	for _, device := range devices {
		if deviceHasFeature(device, feature) {
			return device
		}
	}

	t.Skipf("no devices with feature %q found in the target site", feature)
	return client.Device{}
}

func requireSwitchStack(t *testing.T, config liveAcceptanceConfig) client.SwitchStack {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	stacks, err := apiClient.ListSwitchStacks(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list switch stacks: %v", err)
	}
	if len(stacks) == 0 {
		t.Skip("no switch stacks found in the target site")
	}

	return stacks[0]
}

func requireMcLagDomain(t *testing.T, config liveAcceptanceConfig) client.McLagDomain {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	domains, err := apiClient.ListMcLagDomains(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list mc-lag domains: %v", err)
	}
	if len(domains) == 0 {
		t.Skip("no MC-LAG domains found in the target site")
	}

	return domains[0]
}

func requireLag(t *testing.T, config liveAcceptanceConfig) client.Lag {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	lags, err := apiClient.ListLags(context.Background(), resolveLiveSiteID(t, config))
	if err != nil {
		t.Fatalf("list lags: %v", err)
	}
	if len(lags) == 0 {
		t.Skip("no LAGs found in the target site")
	}

	return lags[0]
}

func resolveLiveSiteID(t *testing.T, config liveAcceptanceConfig) string {
	t.Helper()

	if config.SiteID != "" {
		return config.SiteID
	}

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	sites, err := apiClient.ListSites(context.Background())
	if err != nil {
		t.Fatalf("list sites: %v", err)
	}

	for _, site := range sites {
		if site.Name == config.SiteName {
			return site.ID
		}
	}

	t.Fatalf("site %q not found during live discovery", config.SiteName)
	return ""
}
