package sla_policy

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ref int

func (r ref) GetID() int { return int(r) }

func idList(t *testing.T, ids ...int64) types.List {
	t.Helper()
	values := make([]attr.Value, len(ids))
	for i, id := range ids {
		values[i] = types.Int64Value(id)
	}
	list, diags := types.ListValue(types.Int64Type, values)
	if diags.HasError() {
		t.Fatalf("building list: %v", diags)
	}
	return list
}

func TestIntsToIDListKeepsTheExistingOrder(t *testing.T) {
	tests := []struct {
		name     string
		api      []ref
		existing types.List
		want     types.List
	}{
		{"same IDs in another order", []ref{163275, 163273}, idList(t, 163273, 163275), idList(t, 163273, 163275)},
		{"same order", []ref{1, 2}, idList(t, 1, 2), idList(t, 1, 2)},
		{"an ID was added outside Terraform", []ref{3, 1, 2}, idList(t, 1, 2), idList(t, 3, 1, 2)},
		{"an ID was replaced outside Terraform", []ref{3, 1}, idList(t, 1, 2), idList(t, 3, 1)},
		{"nothing known before (import)", []ref{2, 1}, types.ListNull(types.Int64Type), idList(t, 2, 1)},
		{"unknown before", []ref{2, 1}, types.ListUnknown(types.Int64Type), idList(t, 2, 1)},
		{"no IDs", nil, idList(t, 1), types.ListNull(types.Int64Type)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics
			got := intsToIDList(tt.api, tt.existing, &diags)
			if diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			if !got.Equal(tt.want) {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
