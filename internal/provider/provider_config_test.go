package provider

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProviderRequestTimeoutSeconds(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	validConfig := fmt.Sprintf(`
provider "unifi" {
  api_url                 = %q
  api_key                 = "test-key"
  allow_insecure          = true
  request_timeout_seconds = 300
}

data "unifi_site" "main" {
  name = "Default"
}
`, api.URL())

	invalidConfig := fmt.Sprintf(`
provider "unifi" {
  api_url                 = %q
  api_key                 = "test-key"
  allow_insecure          = true
  request_timeout_seconds = 0
}

data "unifi_site" "main" {
  name = "Default"
}
`, api.URL())

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      invalidConfig,
				ExpectError: regexp.MustCompile(`request_timeout_seconds must be at least 1 second`),
			},
			{
				Config: validConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_site.main", "name", "Default"),
				),
			},
		},
	})
}

func TestResolveTerraformBinaryPrefersSystemPath(t *testing.T) {
	dir := t.TempDir()
	systemPath := filepath.Join(dir, "terraform")
	if err := os.WriteFile(systemPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake system terraform: %v", err)
	}

	lookPathCalled := false
	got, ok := resolveTerraformBinary(systemPath, func(string) (string, error) {
		lookPathCalled = true
		return "/other/terraform", nil
	})
	if !ok {
		t.Fatal("expected resolveTerraformBinary to find system path")
	}
	if got != systemPath {
		t.Fatalf("got %q, want %q", got, systemPath)
	}
	if lookPathCalled {
		t.Fatal("expected system path to take precedence over PATH lookup")
	}
}

func TestResolveTerraformBinaryFallsBackToPath(t *testing.T) {
	missingSystemPath := filepath.Join(t.TempDir(), "missing-terraform")
	got, ok := resolveTerraformBinary(missingSystemPath, func(name string) (string, error) {
		if name != "terraform" {
			t.Fatalf("unexpected lookup binary %q", name)
		}
		return "/home/user/.tfenv/shims/terraform", nil
	})
	if !ok {
		t.Fatal("expected resolveTerraformBinary to fall back to PATH")
	}
	if got != "/home/user/.tfenv/shims/terraform" {
		t.Fatalf("got %q, want %q", got, "/home/user/.tfenv/shims/terraform")
	}
}

func TestResolveTerraformBinaryNotFound(t *testing.T) {
	missingSystemPath := filepath.Join(t.TempDir(), "missing-terraform")
	got, ok := resolveTerraformBinary(missingSystemPath, func(string) (string, error) {
		return "", errors.New("not found")
	})
	if ok || got != "" {
		t.Fatalf("expected not found, got (%q, %v)", got, ok)
	}
}
