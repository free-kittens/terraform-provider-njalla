package provider

import (
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// renameAttributes returns a state upgrader for a schema version that only
// renamed attributes: the values move to the new names, and the rest of the
// state is kept. The keys of renames are the old names.
func renameAttributes(renames map[string]string) resource.StateUpgrader {
	return resource.StateUpgrader{
		StateUpgrader: func(_ context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
			if req.RawState == nil || len(req.RawState.JSON) == 0 {
				resp.Diagnostics.AddError("Unreadable state", "The resource has no state to upgrade.")
				return
			}
			var state map[string]json.RawMessage
			if err := json.Unmarshal(req.RawState.JSON, &state); err != nil {
				resp.Diagnostics.AddError("Unreadable state", err.Error())
				return
			}
			for from, to := range renames {
				if v, ok := state[from]; ok {
					state[to] = v
					delete(state, from)
				}
			}
			b, err := json.Marshal(state)
			if err != nil {
				resp.Diagnostics.AddError("Upgrading the state failed", err.Error())
				return
			}
			resp.DynamicValue = &tfprotov6.DynamicValue{JSON: b}
		},
	}
}
