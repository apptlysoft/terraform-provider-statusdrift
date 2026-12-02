package helpers

import "github.com/hashicorp/terraform-plugin-framework/types"

// MatchIDOrder returns apiIDs in the order of existing (the plan or the prior state)
// when both hold the same IDs, and apiIDs unchanged otherwise. The API returns related
// IDs in its own order, which must not show up as a change of a list attribute.
func MatchIDOrder[T ~int | ~int64](apiIDs []T, existing types.List) []T {
	if existing.IsNull() || existing.IsUnknown() {
		return apiIDs
	}
	elements := existing.Elements()
	if len(elements) != len(apiIDs) {
		return apiIDs
	}
	remaining := make(map[T]int, len(apiIDs))
	for _, id := range apiIDs {
		remaining[id]++
	}
	ordered := make([]T, 0, len(elements))
	for _, element := range elements {
		value, ok := element.(types.Int64)
		if !ok || value.IsNull() || value.IsUnknown() {
			return apiIDs
		}
		id := T(value.ValueInt64())
		if remaining[id] == 0 {
			return apiIDs
		}
		remaining[id]--
		ordered = append(ordered, id)
	}
	return ordered
}
