package helpers

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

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

func TestMatchIDOrder(t *testing.T) {
	tests := []struct {
		name     string
		api      []int
		existing types.List
		want     []int
	}{
		{"same IDs in another order", []int{163275, 163273}, idList(t, 163273, 163275), []int{163273, 163275}},
		{"same order", []int{1, 2}, idList(t, 1, 2), []int{1, 2}},
		{"an ID was added outside Terraform", []int{3, 1, 2}, idList(t, 1, 2), []int{3, 1, 2}},
		{"an ID was replaced outside Terraform", []int{3, 1}, idList(t, 1, 2), []int{3, 1}},
		{"a repeated ID in the configuration", []int{2, 1}, idList(t, 1, 1), []int{2, 1}},
		{"nothing known before (import)", []int{2, 1}, types.ListNull(types.Int64Type), []int{2, 1}},
		{"unknown before", []int{2, 1}, types.ListUnknown(types.Int64Type), []int{2, 1}},
		{"no IDs", nil, idList(t), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchIDOrder(tt.api, tt.existing); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
