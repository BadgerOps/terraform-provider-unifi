package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	gotypes "go/types"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"golang.org/x/tools/go/packages"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func newTestProviderData(t *testing.T, baseURL string) *providerData {
	t.Helper()
	apiClient, err := client.New(client.Config{
		BaseURL: baseURL,
		APIKey:  "test-key",
	})
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return &providerData{client: apiClient}
}

func resourceStateWithModel(t *testing.T, ctx context.Context, r resource.Resource, model any) tfsdk.State {
	t.Helper()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, model); diags.HasError() {
		t.Fatalf("state.Set prior model: %v", diags)
	}
	return state
}

func resourcePlanWithModel(t *testing.T, ctx context.Context, r resource.Resource, model any) tfsdk.Plan {
	t.Helper()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := plan.Set(ctx, model); diags.HasError() {
		t.Fatalf("plan.Set: %v", diags)
	}
	return plan
}

func assertDiagnosticsContain(t *testing.T, diags diag.Diagnostics, wantSubstring string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatalf("expected error diagnostic containing %q, got none", wantSubstring)
	}
	for _, d := range diags.Errors() {
		if strings.Contains(d.Summary(), wantSubstring) || strings.Contains(d.Detail(), wantSubstring) {
			return
		}
	}
	t.Fatalf("expected error diagnostic containing %q, got %v", wantSubstring, diags.Errors())
}

func TestSetStateIfNoError(t *testing.T) {
	ctx := context.Background()
	r := &snmpResource{}
	prior := snmpModel{
		ID:        types.StringValue("site-1"),
		SiteID:    types.StringValue("site-1"),
		Enabled:   types.BoolValue(true),
		EnabledV3: types.BoolValue(false),
	}
	updated := snmpModel{
		ID:        types.StringValue("site-1"),
		SiteID:    types.StringValue("site-1"),
		Enabled:   types.BoolValue(false),
		EnabledV3: types.BoolValue(true),
	}

	t.Run("skips write when diagnostics have error", func(t *testing.T) {
		state := resourceStateWithModel(t, ctx, r, &prior)
		var diags diag.Diagnostics
		diags.AddError("Flattening failed", "bad value")

		setStateIfNoError(ctx, &state, &diags, &updated)

		var got snmpModel
		if d := state.Get(ctx, &got); d.HasError() {
			t.Fatalf("state.Get: %v", d)
		}
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("state was overwritten on error: got %+v, want %+v", got, prior)
		}
	})

	t.Run("writes state when diagnostics are empty", func(t *testing.T) {
		state := resourceStateWithModel(t, ctx, r, &prior)
		var diags diag.Diagnostics

		setStateIfNoError(ctx, &state, &diags, &updated)

		if diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		var got snmpModel
		if d := state.Get(ctx, &got); d.HasError() {
			t.Fatalf("state.Get: %v", d)
		}
		if !reflect.DeepEqual(got, updated) {
			t.Fatalf("state not updated: got %+v, want %+v", got, updated)
		}
	})

	t.Run("writes state when diagnostics only have warnings", func(t *testing.T) {
		state := resourceStateWithModel(t, ctx, r, &prior)
		var diags diag.Diagnostics
		diags.AddWarning("Minor warning", "still valid")

		setStateIfNoError(ctx, &state, &diags, &updated)

		if diags.HasError() {
			t.Fatalf("unexpected error diagnostics: %v", diags)
		}
		if diags.WarningsCount() != 1 {
			t.Fatalf("expected warning to be preserved, got %d warnings", diags.WarningsCount())
		}
		var got snmpModel
		if d := state.Get(ctx, &got); d.HasError() {
			t.Fatalf("state.Get: %v", d)
		}
		if !reflect.DeepEqual(got, updated) {
			t.Fatalf("state not updated on warning-only diagnostics: got %+v, want %+v", got, updated)
		}
	})
}

const tfsdkImportPath = "github.com/hashicorp/terraform-plugin-framework/tfsdk"

func isTFSDKStateType(t gotypes.Type) bool {
	if t == nil {
		return false
	}
	t = gotypes.Unalias(t)
	if ptr, ok := t.(*gotypes.Pointer); ok {
		t = gotypes.Unalias(ptr.Elem())
	}
	named, ok := t.(*gotypes.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == tfsdkImportPath && obj.Name() == "State"
}

func findDirectStateSetReferences(fset *token.FileSet, file *ast.File, info *gotypes.Info, allowInFunc string) []token.Position {
	var violations []token.Position
	var currentFunc string
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		if n == nil {
			return
		}
		if fn, ok := n.(*ast.FuncDecl); ok {
			prev := currentFunc
			currentFunc = fn.Name.Name
			ast.Inspect(fn.Body, func(inner ast.Node) bool {
				walk(inner)
				return false
			})
			currentFunc = prev
			return
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Set" {
			if allowInFunc == "" || currentFunc != allowInFunc {
				var recv gotypes.Type
				if selection, ok := info.Selections[sel]; ok {
					recv = selection.Recv()
				} else {
					recv = info.TypeOf(sel.X)
				}
				if isTFSDKStateType(recv) {
					violations = append(violations, fset.Position(sel.Pos()))
				}
			}
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == n {
				return true
			}
			walk(child)
			return false
		})
	}
	for _, decl := range file.Decls {
		walk(decl)
	}
	return violations
}

type mapImporter map[string]*gotypes.Package

func (m mapImporter) Import(path string) (*gotypes.Package, error) {
	if pkg, ok := m[path]; ok {
		return pkg, nil
	}
	return nil, fmt.Errorf("unexpected import %q in detector self-test", path)
}

func TestNoDirectResourceStateSet(t *testing.T) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
	}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("expected 1 package, got %d", len(pkgs))
	}
	pkg := pkgs[0]
	if len(pkg.Errors) > 0 {
		t.Fatalf("package load errors: %v", pkg.Errors)
	}

	t.Run("all resource and data source files use setStateIfNoError", func(t *testing.T) {
		resourceFiles := 0
		dataSourceFiles := 0
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.Position(file.Pos()).Filename
			base := filepath.Base(filename)
			if strings.HasSuffix(base, "_test.go") {
				continue
			}
			if strings.HasPrefix(base, "resource_") {
				resourceFiles++
			}
			if strings.HasPrefix(base, "data_source_") {
				dataSourceFiles++
			}
			allowFunc := ""
			if base == "helpers.go" {
				allowFunc = "setStateIfNoError"
			}
			for _, pos := range findDirectStateSetReferences(pkg.Fset, file, pkg.TypesInfo, allowFunc) {
				t.Errorf("%s: direct tfsdk.State.Set reference; use setStateIfNoError instead", pos)
			}
		}
		if resourceFiles < 19 {
			t.Fatalf("expected to inspect at least 19 resource_*.go files, inspected %d", resourceFiles)
		}
		if dataSourceFiles < 34 {
			t.Fatalf("expected to inspect at least 34 data_source_*.go files, inspected %d", dataSourceFiles)
		}
	})

	t.Run("detector catches direct calls, aliases, and method values while allowing SetAttribute", func(t *testing.T) {
		tfsdkPkg := pkg.Imports[tfsdkImportPath]
		if tfsdkPkg == nil || tfsdkPkg.Types == nil {
			t.Fatalf("expected %s in package imports", tfsdkImportPath)
		}
		ctxPkg := pkg.Imports["context"]
		if ctxPkg == nil || ctxPkg.Types == nil {
			t.Fatalf("expected context in package imports")
		}
		importer := mapImporter{
			tfsdkImportPath: tfsdkPkg.Types,
			"context":       ctxPkg.Types,
		}

		cases := []struct {
			name     string
			src      string
			wantHits int
		}{
			{
				name: "resp.State.Set",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
type response struct { State tfsdk.State }
func f(ctx context.Context, resp *response) { _ = resp.State.Set(ctx, nil) }`,
				wantHits: 1,
			},
			{
				name: "state.Set parameter",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
func f(ctx context.Context, state *tfsdk.State) { _ = state.Set(ctx, nil) }`,
				wantHits: 1,
			},
			{
				name: "aliased variable s.Set",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
type response struct { State tfsdk.State }
func f(ctx context.Context, resp *response) {
	s := &resp.State
	_ = s.Set(ctx, nil)
}`,
				wantHits: 1,
			},
			{
				name: "type alias State.Set",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
type stateAlias = tfsdk.State
func f(ctx context.Context, a *stateAlias) { _ = a.Set(ctx, nil) }`,
				wantHits: 1,
			},
			{
				name: "method value resp.State.Set",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
type response struct { State tfsdk.State }
func f(ctx context.Context, resp *response) {
	fn := resp.State.Set
	_ = fn(ctx, nil)
}`,
				wantHits: 1,
			},
			{
				name: "State.SetAttribute allowed",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
type response struct { State tfsdk.State }
func f(ctx context.Context, resp *response) { _ = resp.State.SetAttribute }`,
				wantHits: 0,
			},
			{
				name: "ResourceIdentity.Set allowed",
				src: `package p
import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)
func f(ctx context.Context, id *tfsdk.ResourceIdentity) { _ = id.Set(ctx, nil) }`,
				wantHits: 0,
			},
			{
				name: "non-state Set allowed",
				src: `package p
type headerMap struct{}
func (headerMap) Set(k, v string) {}
func f(h headerMap) { h.Set("X-API-KEY", "secret") }`,
				wantHits: 0,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				fset := token.NewFileSet()
				file, err := parser.ParseFile(fset, tc.name+".go", tc.src, 0)
				if err != nil {
					t.Fatalf("parser.ParseFile: %v", err)
				}
				info := &gotypes.Info{
					Types:      make(map[ast.Expr]gotypes.TypeAndValue),
					Selections: make(map[*ast.SelectorExpr]*gotypes.Selection),
				}
				conf := gotypes.Config{Importer: importer}
				if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
					t.Fatalf("types.Config.Check: %v", err)
				}
				hits := findDirectStateSetReferences(fset, file, info, "")
				if len(hits) != tc.wantHits {
					t.Fatalf("got %d violations (%v), want %d", len(hits), hits, tc.wantHits)
				}
			})
		}
	})
}

func TestDeviceManagementNetworkFlattenErrorPreservesState(t *testing.T) {
	ctx := context.Background()

	t.Run("Read preserves prior state on unmapped legacy network ID", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		seedPortOverrides(api)
		api.legacyDevices[1]["mgmt_network_id"] = "legacy-wan"

		r := &deviceManagementNetworkResource{providerData: newTestProviderData(t, api.URL())}
		prior := deviceManagementNetworkModel{
			ID:        types.StringValue(deviceManagementNetworkID(api.siteID, portOverrideSwitchMAC)),
			SiteID:    types.StringValue(api.siteID),
			DeviceMAC: types.StringValue(portOverrideSwitchMAC),
			NetworkID: types.StringValue(portOverrideFamilyID),
		}
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		resp := resource.ReadResponse{State: priorState}

		r.Read(ctx, resource.ReadRequest{State: priorState}, &resp)

		assertDiagnosticsContain(t, resp.Diagnostics, "Network without an integration ID")
		var got deviceManagementNetworkModel
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatalf("resp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior state overwritten: got %+v, want %+v", got, prior)
		}
	})

	t.Run("apply preserves prior state on unmapped legacy network ID", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		seedPortOverrides(api)

		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodPut && strings.Contains(req.URL.Path, "/rest/device/") {
				api.mu.Lock()
				api.legacyDevices[1]["mgmt_network_id"] = "legacy-wan"
				api.mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[]}`))
				return
			}
			api.server.Config.Handler.ServeHTTP(w, req)
		}))
		defer proxy.Close()

		r := &deviceManagementNetworkResource{providerData: newTestProviderData(t, proxy.URL)}
		prior := deviceManagementNetworkModel{
			ID:        types.StringValue(deviceManagementNetworkID(api.siteID, portOverrideSwitchMAC)),
			SiteID:    types.StringValue(api.siteID),
			DeviceMAC: types.StringValue(portOverrideSwitchMAC),
			NetworkID: types.StringValue(portOverrideFamilyID),
		}
		planned := deviceManagementNetworkModel{
			ID:        types.StringValue(deviceManagementNetworkID(api.siteID, portOverrideSwitchMAC)),
			SiteID:    types.StringValue(api.siteID),
			DeviceMAC: types.StringValue(portOverrideSwitchMAC),
			NetworkID: types.StringValue(portOverrideDefaultID),
		}
		state := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics

		r.apply(ctx, plan, &state, &diags)

		assertDiagnosticsContain(t, diags, "Network without an integration ID")
		var got deviceManagementNetworkModel
		if d := state.Get(ctx, &got); d.HasError() {
			t.Fatalf("state.Get: %v", d)
		}
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior state overwritten: got %+v, want %+v", got, prior)
		}
	})
}

func TestDevicePortOverrideFlattenErrorPreservesState(t *testing.T) {
	ctx := context.Background()

	t.Run("Read preserves prior state on unmapped legacy network ID", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		seedPortOverrides(api)
		portEntry(api, 2)["native_networkconf_id"] = "legacy-wan"

		r := &devicePortOverrideResource{providerData: newTestProviderData(t, api.URL())}
		emptyExcluded, d := types.SetValueFrom(ctx, types.StringType, []string{})
		if d.HasError() {
			t.Fatalf("SetValueFrom: %v", d)
		}
		prior := devicePortOverrideModel{
			ID:                 types.StringValue(devicePortOverrideID(api.siteID, portOverrideSwitchMAC, 2)),
			SiteID:             types.StringValue(api.siteID),
			DeviceMAC:          types.StringValue(portOverrideSwitchMAC),
			PortIdx:            types.Int64Value(2),
			Name:               types.StringValue("Port 2"),
			NativeNetworkID:    types.StringValue(portOverrideFamilyID),
			TaggedVLANMgmt:     types.StringValue("block_all"),
			ExcludedNetworkIDs: emptyExcluded,
		}
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		resp := resource.ReadResponse{State: priorState}

		r.Read(ctx, resource.ReadRequest{State: priorState}, &resp)

		assertDiagnosticsContain(t, resp.Diagnostics, "Network without an integration ID")
		var got devicePortOverrideModel
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatalf("resp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior state overwritten: got %+v, want %+v", got, prior)
		}
	})

	t.Run("apply preserves prior state on unmapped legacy network ID", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		seedPortOverrides(api)
		portEntry(api, 2)["excluded_networkconf_ids"] = []any{"legacy-wan"}

		r := &devicePortOverrideResource{providerData: newTestProviderData(t, api.URL())}
		emptyExcluded, d := types.SetValueFrom(ctx, types.StringType, []string{})
		if d.HasError() {
			t.Fatalf("SetValueFrom: %v", d)
		}
		prior := devicePortOverrideModel{
			ID:                 types.StringValue(devicePortOverrideID(api.siteID, portOverrideSwitchMAC, 2)),
			SiteID:             types.StringValue(api.siteID),
			DeviceMAC:          types.StringValue(portOverrideSwitchMAC),
			PortIdx:            types.Int64Value(2),
			Name:               types.StringValue("Port 2"),
			NativeNetworkID:    types.StringValue(portOverrideFamilyID),
			TaggedVLANMgmt:     types.StringValue("block_all"),
			ExcludedNetworkIDs: emptyExcluded,
		}
		planned := prior
		planned.Name = types.StringValue("Updated Port 2")
		planned.ExcludedNetworkIDs = types.SetNull(types.StringType)

		state := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics

		r.apply(ctx, plan, &state, &diags)

		assertDiagnosticsContain(t, diags, "Network without an integration ID")
		var got devicePortOverrideModel
		if d := state.Get(ctx, &got); d.HasError() {
			t.Fatalf("state.Get: %v", d)
		}
		if !reflect.DeepEqual(got, prior) {
			t.Fatalf("prior state overwritten: got %+v, want %+v", got, prior)
		}
	})
}

func TestSiteSettingFlattenErrorsPreserveState(t *testing.T) {
	ctx := context.Background()

	t.Run("setting_device_management Read and apply", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		api.siteSettings["mgmt"]["auto_upgrade_hour"] = "not-an-integer"

		r := &deviceManagementResource{providerData: newTestProviderData(t, api.URL())}
		prior := deviceManagementModel{
			ID:                     types.StringValue(api.siteID),
			SiteID:                 types.StringValue(api.siteID),
			SSHEnabled:             types.BoolValue(true),
			SSHPasswordAuthEnabled: types.BoolValue(true),
			AutoUpgrade:            types.BoolValue(true),
			AutoUpgradeHour:        types.Int64Value(3),
		}

		// Read
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		readResp := resource.ReadResponse{State: priorState}
		r.Read(ctx, resource.ReadRequest{State: priorState}, &readResp)
		assertDiagnosticsContain(t, readResp.Diagnostics, "Unexpected setting value")
		var gotRead deviceManagementModel
		if d := readResp.State.Get(ctx, &gotRead); d.HasError() {
			t.Fatalf("readResp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(gotRead, prior) {
			t.Fatalf("Read overwrote prior state: got %+v, want %+v", gotRead, prior)
		}

		// apply
		planned := prior
		planned.SSHEnabled = types.BoolValue(false)
		planned.AutoUpgradeHour = types.Int64Null()
		applyState := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics
		r.apply(ctx, plan, &applyState, &diags)
		assertDiagnosticsContain(t, diags, "Unexpected setting value")
		var gotApply deviceManagementModel
		if d := applyState.Get(ctx, &gotApply); d.HasError() {
			t.Fatalf("applyState.Get: %v", d)
		}
		if !reflect.DeepEqual(gotApply, prior) {
			t.Fatalf("apply overwrote prior state: got %+v, want %+v", gotApply, prior)
		}
	})

	t.Run("setting_ntp Read and apply", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		api.siteSettings["ntp"]["ntp_server_2"] = 12345

		r := &ntpResource{providerData: newTestProviderData(t, api.URL())}
		servers, d := types.ListValueFrom(ctx, types.StringType, []string{"0.ubnt.pool.ntp.org"})
		if d.HasError() {
			t.Fatalf("ListValueFrom: %v", d)
		}
		prior := ntpModel{
			ID:      types.StringValue(api.siteID),
			SiteID:  types.StringValue(api.siteID),
			Mode:    types.StringValue("auto"),
			Servers: servers,
		}

		// Read
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		readResp := resource.ReadResponse{State: priorState}
		r.Read(ctx, resource.ReadRequest{State: priorState}, &readResp)
		assertDiagnosticsContain(t, readResp.Diagnostics, "Unexpected setting value")
		var gotRead ntpModel
		if d := readResp.State.Get(ctx, &gotRead); d.HasError() {
			t.Fatalf("readResp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(gotRead, prior) {
			t.Fatalf("Read overwrote prior state: got %+v, want %+v", gotRead, prior)
		}

		// apply
		planned := ntpModel{
			ID:      types.StringValue(api.siteID),
			SiteID:  types.StringValue(api.siteID),
			Mode:    types.StringValue("auto"),
			Servers: types.ListNull(types.StringType),
		}
		applyState := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics
		r.apply(ctx, plan, &applyState, &diags)
		assertDiagnosticsContain(t, diags, "Unexpected setting value")
		var gotApply ntpModel
		if d := applyState.Get(ctx, &gotApply); d.HasError() {
			t.Fatalf("applyState.Get: %v", d)
		}
		if !reflect.DeepEqual(gotApply, prior) {
			t.Fatalf("apply overwrote prior state: got %+v, want %+v", gotApply, prior)
		}
	})

	t.Run("setting_remote_syslog Read and apply", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		api.siteSettings["rsyslogd"]["port"] = "not-a-port"

		r := &remoteSyslogResource{providerData: newTestProviderData(t, api.URL())}
		contents, d := types.SetValueFrom(ctx, types.StringType, []string{"device"})
		if d.HasError() {
			t.Fatalf("SetValueFrom: %v", d)
		}
		prior := remoteSyslogModel{
			ID:                          types.StringValue(api.siteID),
			SiteID:                      types.StringValue(api.siteID),
			Enabled:                     types.BoolValue(false),
			IP:                          types.StringValue("192.0.2.10"),
			Port:                        types.Int64Value(514),
			Contents:                    contents,
			LogAllContents:              types.BoolValue(false),
			ThisController:              types.BoolValue(false),
			ThisControllerEncryptedOnly: types.BoolValue(false),
			NetconsoleEnabled:           types.BoolValue(false),
		}

		// Read
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		readResp := resource.ReadResponse{State: priorState}
		r.Read(ctx, resource.ReadRequest{State: priorState}, &readResp)
		assertDiagnosticsContain(t, readResp.Diagnostics, "Unexpected setting value")
		var gotRead remoteSyslogModel
		if d := readResp.State.Get(ctx, &gotRead); d.HasError() {
			t.Fatalf("readResp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(gotRead, prior) {
			t.Fatalf("Read overwrote prior state: got %+v, want %+v", gotRead, prior)
		}

		// apply
		planned := prior
		planned.Port = types.Int64Null()
		applyState := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics
		r.apply(ctx, plan, &applyState, &diags)
		assertDiagnosticsContain(t, diags, "Unexpected setting value")
		var gotApply remoteSyslogModel
		if d := applyState.Get(ctx, &gotApply); d.HasError() {
			t.Fatalf("applyState.Get: %v", d)
		}
		if !reflect.DeepEqual(gotApply, prior) {
			t.Fatalf("apply overwrote prior state: got %+v, want %+v", gotApply, prior)
		}
	})

	t.Run("setting_snmp Read and apply", func(t *testing.T) {
		api := newMockUniFiAPI(t)
		defer api.Close()
		api.siteSettings["snmp"]["enabledV3"] = "not-a-bool"

		r := &snmpResource{providerData: newTestProviderData(t, api.URL())}
		prior := snmpModel{
			ID:        types.StringValue(api.siteID),
			SiteID:    types.StringValue(api.siteID),
			Enabled:   types.BoolValue(true),
			EnabledV3: types.BoolValue(false),
		}

		// Read
		priorState := resourceStateWithModel(t, ctx, r, &prior)
		readResp := resource.ReadResponse{State: priorState}
		r.Read(ctx, resource.ReadRequest{State: priorState}, &readResp)
		assertDiagnosticsContain(t, readResp.Diagnostics, "Unexpected setting value")
		var gotRead snmpModel
		if d := readResp.State.Get(ctx, &gotRead); d.HasError() {
			t.Fatalf("readResp.State.Get: %v", d)
		}
		if !reflect.DeepEqual(gotRead, prior) {
			t.Fatalf("Read overwrote prior state: got %+v, want %+v", gotRead, prior)
		}

		// apply
		planned := snmpModel{
			ID:        types.StringValue(api.siteID),
			SiteID:    types.StringValue(api.siteID),
			Enabled:   types.BoolValue(false),
			EnabledV3: types.BoolNull(),
		}
		applyState := resourceStateWithModel(t, ctx, r, &prior)
		plan := resourcePlanWithModel(t, ctx, r, &planned)
		var diags diag.Diagnostics
		r.apply(ctx, plan, &applyState, &diags)
		assertDiagnosticsContain(t, diags, "Unexpected setting value")
		var gotApply snmpModel
		if d := applyState.Get(ctx, &gotApply); d.HasError() {
			t.Fatalf("applyState.Get: %v", d)
		}
		if !reflect.DeepEqual(gotApply, prior) {
			t.Fatalf("apply overwrote prior state: got %+v, want %+v", gotApply, prior)
		}
	})
}

func TestWANSLAFlattenErrorPreservesState(t *testing.T) {
	ctx := context.Background()
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.wanSLAs = []map[string]any{mockWANSLA()}

	r := &wanSLAResource{providerData: newTestProviderData(t, api.URL())}
	monitorObj, d := types.ObjectValue(wanSLAMonitorAttrTypes, map[string]attr.Value{
		"type":              types.StringValue("ICMP"),
		"target":            types.StringValue("1.1.1.1"),
		"domain":            types.StringNull(),
		"interval":          types.Int64Value(1),
		"time_period":       types.Int64Value(60),
		"loss_threshold":    types.Int64Value(25),
		"latency_threshold": types.Int64Value(500),
		"jitter_threshold":  types.Int64Null(),
		"threshold_policy":  types.StringValue("any"),
	})
	if d.HasError() {
		t.Fatalf("ObjectValue: %v", d)
	}
	monitors, d := types.ListValue(types.ObjectType{AttrTypes: wanSLAMonitorAttrTypes}, []attr.Value{monitorObj})
	if d.HasError() {
		t.Fatalf("ListValue: %v", d)
	}
	prior := wanSLAModel{
		ID:                types.StringValue("sla-meo"),
		SiteID:            types.StringValue(api.siteID),
		Name:              types.StringValue("ping 1.1.1.1"),
		MonitorHealthType: types.StringValue("ALL"),
		Monitors:          monitors,
	}
	planned := prior
	planned.Name = types.StringValue("updated ping")

	priorState := resourceStateWithModel(t, ctx, r, &prior)
	plan := resourcePlanWithModel(t, ctx, r, &planned)

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	// Inject a flattening error in flattenWANSLAWithAttrTypes on this resource instance
	// rather than mutating the package-level wanSLAMonitorAttrTypes map.
	brokenAttrTypes := make(map[string]attr.Type, len(wanSLAMonitorAttrTypes)+1)
	for k, v := range wanSLAMonitorAttrTypes {
		brokenAttrTypes[k] = v
	}
	brokenAttrTypes["injected_missing_attr"] = types.StringType
	r.monitorAttrTypes = brokenAttrTypes

	t.Run("Read preserves prior state", func(t *testing.T) {
		resp := resource.ReadResponse{State: priorState}
		r.Read(ctx, resource.ReadRequest{State: priorState}, &resp)
		assertDiagnosticsContain(t, resp.Diagnostics, "Missing Object Attribute Value")
		if !resp.State.Raw.Equal(priorState.Raw) {
			t.Fatalf("Read overwrote prior state: got %v, want %v", resp.State.Raw, priorState.Raw)
		}
	})

	t.Run("Update preserves prior state", func(t *testing.T) {
		resp := resource.UpdateResponse{State: priorState}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: priorState}, &resp)
		assertDiagnosticsContain(t, resp.Diagnostics, "Missing Object Attribute Value")
		if !resp.State.Raw.Equal(priorState.Raw) {
			t.Fatalf("Update overwrote prior state: got %v, want %v", resp.State.Raw, priorState.Raw)
		}
	})

	t.Run("Create tracks ID on flatten error", func(t *testing.T) {
		resp := resource.CreateResponse{
			State: tfsdk.State{
				Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
				Schema: schemaResp.Schema,
			},
		}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
		assertDiagnosticsContain(t, resp.Diagnostics, "Missing Object Attribute Value")
		if resp.State.Raw.IsNull() {
			t.Fatalf("Create left state completely null after successful POST; expected ID to be tracked")
		}
		var got wanSLAModel
		if d := resp.State.Get(ctx, &got); d.HasError() {
			t.Fatalf("resp.State.Get: %v", d)
		}
		api.mu.Lock()
		createdID, _ := api.wanSLAs[len(api.wanSLAs)-1]["_id"].(string)
		api.mu.Unlock()
		if createdID == "" {
			t.Fatalf("expected mock API to record created WAN SLA ID")
		}
		if got.ID.ValueString() != createdID {
			t.Fatalf("Create state ID = %q, want %q", got.ID.ValueString(), createdID)
		}
		if got.SiteID.ValueString() != api.siteID {
			t.Fatalf("Create state SiteID = %q, want %q", got.SiteID.ValueString(), api.siteID)
		}
		if !got.Name.IsNull() || !got.MonitorHealthType.IsNull() || !got.Monitors.IsNull() {
			t.Fatalf("Create wrote non-identity attributes on flattening error: %+v", got)
		}
	})
}

func TestNetworkWriteStatePreservesPriorStateOnError(t *testing.T) {
	ctx := context.Background()
	r := &networkResource{}

	var priorNetwork client.Network
	if err := json.Unmarshal([]byte(`{
		"id":"00000000-0000-4000-8000-000000000001",
		"name":"Prior network","management":"GATEWAY","enabled":true,"vlanId":100,
		"ipv4Configuration":{"autoScaleEnabled":false,"hostIpAddress":"192.0.2.1","prefixLength":24}
	}`), &priorNetwork); err != nil {
		t.Fatal(err)
	}
	var nextNetwork client.Network
	if err := json.Unmarshal([]byte(`{
		"id":"00000000-0000-4000-8000-000000000001",
		"name":"Corrupted network","management":"GATEWAY","enabled":false,"vlanId":200,
		"ipv4Configuration":{"autoScaleEnabled":false,"hostIpAddress":"192.0.2.99","prefixLength":24}
	}`), &nextNetwork); err != nil {
		t.Fatal(err)
	}

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	state := tfsdk.State{Schema: schemaResp.Schema}
	siteID := types.StringValue("00000000-0000-4000-8000-000000000002")

	var setupDiags diag.Diagnostics
	r.writeState(ctx, &state, &setupDiags, siteID, &priorNetwork)
	if setupDiags.HasError() {
		t.Fatalf("initial writeState: %v", setupDiags)
	}
	var priorModel networkResourceModel
	if d := state.Get(ctx, &priorModel); d.HasError() {
		t.Fatalf("state.Get prior: %v", d)
	}

	var errDiags diag.Diagnostics
	errDiags.AddError("Injected flattening error", "simulated IPv4 configuration error")
	r.writeState(ctx, &state, &errDiags, siteID, &nextNetwork)

	var got networkResourceModel
	if d := state.Get(ctx, &got); d.HasError() {
		t.Fatalf("state.Get after error: %v", d)
	}
	if !reflect.DeepEqual(got, priorModel) {
		t.Fatalf("writeState overwrote prior state on error: got %+v, want %+v", got, priorModel)
	}
}
