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

func writeFakeBinary(t *testing.T, dir, name, versionOutput string) string {
	t.Helper()
	binPath := filepath.Join(dir, name)
	script := fmt.Sprintf("#!/bin/sh\necho %q\n", versionOutput)
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake binary %s: %v", name, err)
	}
	return binPath
}

func TestResolveTerraformBinaryPrefersPathOverSystemPath(t *testing.T) {
	dir := t.TempDir()
	pathBinary := writeFakeBinary(t, dir, "path-terraform", "Terraform v1.5.7")
	systemPath := writeFakeBinary(t, dir, "system-terraform", "Terraform v1.5.0")

	got, ok := resolveTerraformBinary(systemPath, func(name string) (string, error) {
		if name != "terraform" {
			t.Fatalf("unexpected lookup binary %q", name)
		}
		return pathBinary, nil
	})
	if !ok {
		t.Fatal("expected resolveTerraformBinary to find PATH binary")
	}
	if got != pathBinary {
		t.Fatalf("got %q, want %q", got, pathBinary)
	}
}

func TestResolveTerraformBinaryFallsBackToSystemPath(t *testing.T) {
	dir := t.TempDir()
	systemPath := writeFakeBinary(t, dir, "system-terraform", "Terraform v1.5.7")

	got, ok := resolveTerraformBinary(systemPath, func(string) (string, error) {
		return "", errors.New("not found")
	})
	if !ok {
		t.Fatal("expected resolveTerraformBinary to fall back to system path")
	}
	if got != systemPath {
		t.Fatalf("got %q, want %q", got, systemPath)
	}
}

func TestResolveTerraformBinarySkipsOpenTofuShimOnPath(t *testing.T) {
	dir := t.TempDir()
	tofuShim := writeFakeBinary(t, dir, "tofu-terraform", "OpenTofu v1.11.6")
	systemPath := writeFakeBinary(t, dir, "system-terraform", "Terraform v1.5.7")

	got, ok := resolveTerraformBinary(systemPath, func(string) (string, error) {
		return tofuShim, nil
	})
	if !ok {
		t.Fatal("expected resolveTerraformBinary to fall back to system path when PATH has OpenTofu shim")
	}
	if got != systemPath {
		t.Fatalf("got %q, want %q", got, systemPath)
	}
}

func TestResolveTerraformBinaryRejectsOpenTofuEverywhere(t *testing.T) {
	dir := t.TempDir()
	tofuPath := writeFakeBinary(t, dir, "tofu-path", "OpenTofu v1.11.6")
	tofuSystem := writeFakeBinary(t, dir, "tofu-system", "OpenTofu v1.11.6")

	got, ok := resolveTerraformBinary(tofuSystem, func(string) (string, error) {
		return tofuPath, nil
	})
	if ok || got != "" {
		t.Fatalf("expected OpenTofu binaries to be rejected, got (%q, %v)", got, ok)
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
