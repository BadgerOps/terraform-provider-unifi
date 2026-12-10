package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// useStateUnlessChanged keeps a computed value from state, like
// UseStateForUnknown, but only while none of the given attributes change: the
// controller may assign a new value then, and a plan that promised the old one
// would fail the apply with "inconsistent result after apply".
type useStateUnlessChanged struct{ attributes []string }

func (m useStateUnlessChanged) Description(context.Context) string {
	return "Keeps the value from state unless one of the attributes it depends on changes."
}

func (m useStateUnlessChanged) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useStateUnlessChanged) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.StateValue.IsNull() || !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, attribute := range m.attributes {
		var planned, stored types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attribute), &planned)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attribute), &stored)...)
		if resp.Diagnostics.HasError() || !planned.Equal(stored) {
			return
		}
	}
	resp.PlanValue = req.StateValue
}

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
