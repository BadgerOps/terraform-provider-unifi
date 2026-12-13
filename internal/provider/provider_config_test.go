package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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

func TestProviderConfigureUnknownAttributes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p := &unifiProvider{version: "test"}
	var schemaResp provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema() diagnostics = %v", schemaResp.Diagnostics)
	}
	rawType := schemaResp.Schema.Type().TerraformType(ctx)

	newConfig := func(overrides map[string]tftypes.Value) tfsdk.Config {
		values := map[string]tftypes.Value{
			"api_url":                 tftypes.NewValue(tftypes.String, "https://unifi.example.com"),
			"api_key":                 tftypes.NewValue(tftypes.String, "test-api-key"),
			"allow_insecure":          tftypes.NewValue(tftypes.Bool, nil),
			"request_timeout_seconds": tftypes.NewValue(tftypes.Number, nil),
			"tls_certificate_sha256":  tftypes.NewValue(tftypes.String, nil),
		}
		for k, v := range overrides {
			values[k] = v
		}
		return tfsdk.Config{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(rawType, values),
		}
	}

	testCases := []struct {
		name      string
		overrides map[string]tftypes.Value
		wantPaths []path.Path
	}{
		{
			name: "unknown api_url",
			overrides: map[string]tftypes.Value{
				"api_url": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{path.Root("api_url")},
		},
		{
			name: "unknown api_key",
			overrides: map[string]tftypes.Value{
				"api_key": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{path.Root("api_key")},
		},
		{
			name: "unknown allow_insecure",
			overrides: map[string]tftypes.Value{
				"allow_insecure": tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{path.Root("allow_insecure")},
		},
		{
			name: "unknown request_timeout_seconds",
			overrides: map[string]tftypes.Value{
				"request_timeout_seconds": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{path.Root("request_timeout_seconds")},
		},
		{
			name: "unknown tls_certificate_sha256",
			overrides: map[string]tftypes.Value{
				"tls_certificate_sha256": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{path.Root("tls_certificate_sha256")},
		},
		{
			name: "multiple unknown attributes reported together",
			overrides: map[string]tftypes.Value{
				"api_url":                tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"tls_certificate_sha256": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{
				path.Root("api_url"),
				path.Root("tls_certificate_sha256"),
			},
		},
		{
			name: "all attributes unknown",
			overrides: map[string]tftypes.Value{
				"api_url":                 tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"api_key":                 tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"allow_insecure":          tftypes.NewValue(tftypes.Bool, tftypes.UnknownValue),
				"request_timeout_seconds": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue),
				"tls_certificate_sha256":  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			},
			wantPaths: []path.Path{
				path.Root("api_url"),
				path.Root("api_key"),
				path.Root("allow_insecure"),
				path.Root("request_timeout_seconds"),
				path.Root("tls_certificate_sha256"),
			},
		},
		{
			name: "unknown attribute stops before timeout validation",
			overrides: map[string]tftypes.Value{
				"api_url":                 tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"request_timeout_seconds": tftypes.NewValue(tftypes.Number, 0),
			},
			wantPaths: []path.Path{path.Root("api_url")},
		},
		{
			name:      "known required attributes with null optional attributes",
			overrides: nil,
			wantPaths: nil,
		},
		{
			name: "all known valid attributes",
			overrides: map[string]tftypes.Value{
				"api_url":                 tftypes.NewValue(tftypes.String, "https://unifi.example.com"),
				"api_key":                 tftypes.NewValue(tftypes.String, "test-api-key"),
				"allow_insecure":          tftypes.NewValue(tftypes.Bool, false),
				"request_timeout_seconds": tftypes.NewValue(tftypes.Number, 60),
				"tls_certificate_sha256":  tftypes.NewValue(tftypes.String, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
			},
			wantPaths: nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var resp provider.ConfigureResponse
			p.Configure(ctx, provider.ConfigureRequest{Config: newConfig(tc.overrides)}, &resp)

			if len(tc.wantPaths) == 0 {
				if resp.Diagnostics.HasError() {
					t.Fatalf("Configure() diagnostics = %v, want no errors", resp.Diagnostics)
				}
				if resp.ResourceData == nil {
					t.Fatal("Configure() ResourceData = nil, want non-nil")
				}
				if resp.DataSourceData == nil {
					t.Fatal("Configure() DataSourceData = nil, want non-nil")
				}
				return
			}

			if !resp.Diagnostics.HasError() {
				t.Fatalf("Configure() diagnostics = %v, want errors for paths %v", resp.Diagnostics, tc.wantPaths)
			}
			if resp.ResourceData != nil {
				t.Fatalf("Configure() ResourceData = %v, want nil on error", resp.ResourceData)
			}
			if resp.DataSourceData != nil {
				t.Fatalf("Configure() DataSourceData = %v, want nil on error", resp.DataSourceData)
			}
			if got := resp.Diagnostics.ErrorsCount(); got != len(tc.wantPaths) {
				t.Fatalf("Configure() error count = %d, want %d: %v", got, len(tc.wantPaths), resp.Diagnostics)
			}

			for i, wantPath := range tc.wantPaths {
				withPath, ok := resp.Diagnostics[i].(diag.DiagnosticWithPath)
				if !ok {
					t.Fatalf("diagnostic[%d] (%T) carries no attribute path", i, resp.Diagnostics[i])
				}
				if !withPath.Path().Equal(wantPath) {
					t.Fatalf("diagnostic[%d] path = %s, want %s", i, withPath.Path(), wantPath)
				}
			}
		})
	}
}
