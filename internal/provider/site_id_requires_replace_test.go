package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Every resource addresses its controller objects through site_id, and Update
// uses the planned site with the ID from state. A changed site_id must
// therefore plan a replacement, never an in-place update that sends the old
// object's ID to another site.
func TestResourceSiteIDRequiresReplace(t *testing.T) {
	ctx := context.Background()
	p := &unifiProvider{}
	for _, newResource := range p.Resources(ctx) {
		r := newResource()

		var metadata resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "unifi"}, &metadata)

		var response resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &response)
		if response.Diagnostics.HasError() {
			t.Fatalf("%s: schema: %v", metadata.TypeName, response.Diagnostics)
		}

		t.Run(metadata.TypeName, func(t *testing.T) {
			attribute, ok := response.Schema.Attributes["site_id"].(schema.StringAttribute)
			if !ok {
				t.Fatal("site_id is not a string attribute")
			}
			for _, modifier := range attribute.PlanModifiers {
				if strings.Contains(modifier.Description(ctx), "destroy and recreate") {
					return
				}
			}
			t.Fatal("site_id has no RequiresReplace plan modifier")
		})
	}
}
