package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// firewallPolicyOrderingIDFromScope plans the ordering's synthetic ID from its
// scope instead of leaving it unknown: it is derived from site and zones only,
// so every in-place change of the ordering showed `id` as known after apply.
type firewallPolicyOrderingIDFromScope struct{}

func (firewallPolicyOrderingIDFromScope) Description(context.Context) string {
	return "Plans the ID as <site_id>/<source_zone_id>/<destination_zone_id>."
}

func (m firewallPolicyOrderingIDFromScope) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (firewallPolicyOrderingIDFromScope) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.PlanValue.IsUnknown() || req.Plan.Raw.IsNull() {
		return
	}
	parts := make([]string, 0, 3)
	for _, attribute := range []string{"site_id", "source_zone_id", "destination_zone_id"} {
		var value types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attribute), &value)...)
		if resp.Diagnostics.HasError() || value.IsUnknown() || value.IsNull() {
			return
		}
		parts = append(parts, value.ValueString())
	}
	resp.PlanValue = types.StringValue(firewallPolicyOrderingResourceID(parts[0], parts[1], parts[2]))
}
