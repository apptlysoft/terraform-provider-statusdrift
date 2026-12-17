package on_call_policy

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

// fakePolicies behaves like the API: the default policy is not deleted while another
// organization-wide policy exists, or never when strict is set (the API before that rule).
type fakePolicies struct {
	policies []apiclient.OnCallPolicy
	strict   bool
	// vanishOnSetDefault removes that policy when it is about to become the default,
	// as a parallel delete would.
	vanishOnSetDefault int
	setDefaultCalls    []int
}

func (f *fakePolicies) index(id int) int {
	for i, p := range f.policies {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func (f *fakePolicies) remove(id int) {
	if i := f.index(id); i >= 0 {
		f.policies = append(f.policies[:i:i], f.policies[i+1:]...)
	}
}

func (f *fakePolicies) DeleteOnCallPolicy(id int) error {
	i := f.index(id)
	if i < 0 {
		return &apiclient.APIError{StatusCode: 404, Message: "On-call policy not found."}
	}
	if f.policies[i].IsDefault {
		others := 0
		for _, p := range f.policies {
			if p.ID != id && p.ScopeType == "org_default" {
				others++
			}
		}
		if f.strict || others > 0 {
			return &apiclient.APIError{StatusCode: 400, Message: "The default on-call policy cannot be deleted."}
		}
	}
	f.remove(id)
	return nil
}

func (f *fakePolicies) ListOnCallPolicies() ([]apiclient.OnCallPolicy, error) {
	return append([]apiclient.OnCallPolicy(nil), f.policies...), nil
}

func (f *fakePolicies) SetDefaultOnCallPolicy(id int) (*apiclient.OnCallPolicy, error) {
	f.setDefaultCalls = append(f.setDefaultCalls, id)
	if id == f.vanishOnSetDefault {
		f.remove(id)
	}
	i := f.index(id)
	if i < 0 {
		return nil, &apiclient.APIError{StatusCode: 404, Message: "On-call policy not found."}
	}
	for j := range f.policies {
		f.policies[j].IsDefault = j == i
	}
	return &f.policies[i], nil
}

func policy(id int, scope string, isDefault bool) apiclient.OnCallPolicy {
	return apiclient.OnCallPolicy{ID: id, Name: "policy", ScopeType: scope, IsDefault: isDefault}
}

func TestDeletePolicyThatIsNotTheDefault(t *testing.T) {
	client := &fakePolicies{policies: []apiclient.OnCallPolicy{policy(1, "org_default", true), policy(2, "org_default", false)}}

	newDefault, err := deletePolicy(client, 2)

	if err != nil || newDefault != nil {
		t.Fatalf("got (%v, %v), want (nil, nil)", newDefault, err)
	}
	if len(client.setDefaultCalls) != 0 || client.index(2) >= 0 {
		t.Errorf("policy 2 should be deleted with the default untouched: %+v", client)
	}
}

func TestDeletePolicyHandsTheDefaultToTheOldestOrganizationPolicy(t *testing.T) {
	client := &fakePolicies{policies: []apiclient.OnCallPolicy{
		policy(9, "org_default", false),
		policy(5, "org_default", true),
		policy(3, "monitor_group", false),
		policy(7, "org_default", false),
	}}

	newDefault, err := deletePolicy(client, 5)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newDefault == nil || newDefault.ID != 7 {
		t.Fatalf("new default = %+v, want policy 7", newDefault)
	}
	if client.index(5) >= 0 || !client.policies[client.index(7)].IsDefault {
		t.Errorf("policy 5 should be gone and 7 the default: %+v", client.policies)
	}
}

func TestDeleteTheLastOrganizationPolicy(t *testing.T) {
	client := &fakePolicies{policies: []apiclient.OnCallPolicy{policy(5, "org_default", true), policy(3, "monitor_group", false)}}

	newDefault, err := deletePolicy(client, 5)

	if err != nil || newDefault != nil {
		t.Fatalf("got (%v, %v), want (nil, nil)", newDefault, err)
	}
}

func TestDeletePolicyReportsTheRefusalWhenNothingCanTakeTheDefault(t *testing.T) {
	client := &fakePolicies{strict: true, policies: []apiclient.OnCallPolicy{policy(5, "org_default", true), policy(3, "monitor_group", false)}}

	newDefault, err := deletePolicy(client, 5)

	if !apiclient.IsBadRequest(err) || newDefault != nil {
		t.Fatalf("got (%v, %v), want the API refusal", newDefault, err)
	}
	if len(client.setDefaultCalls) != 0 {
		t.Errorf("a group policy must not be made the default: %v", client.setDefaultCalls)
	}
}

func TestDeletePolicyLooksAgainWhenTheSuccessorIsDeletedMeanwhile(t *testing.T) {
	client := &fakePolicies{vanishOnSetDefault: 6, policies: []apiclient.OnCallPolicy{
		policy(5, "org_default", true),
		policy(6, "org_default", false),
		policy(7, "org_default", false),
	}}

	newDefault, err := deletePolicy(client, 5)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newDefault == nil || newDefault.ID != 7 {
		t.Fatalf("new default = %+v, want policy 7", newDefault)
	}
}

func TestDeletePolicyPassesOtherErrorsThrough(t *testing.T) {
	client := &fakePolicies{}

	_, err := deletePolicy(client, 5)

	var apiErr *apiclient.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 {
		t.Fatalf("got %v, want the 404", err)
	}
}

// The API makes the first organization-wide policy of an organization the
// default, so is_default has no default of its own: left out, it is what the
// API says, and a new policy that became the default is no inconsistent result.
func TestIsDefaultFollowsTheAPIWhenLeftOut(t *testing.T) {
	var resp resource.SchemaResponse
	NewResource().Schema(context.Background(), resource.SchemaRequest{}, &resp)
	attribute, ok := resp.Schema.Attributes["is_default"].(schema.BoolAttribute)
	if !ok {
		t.Fatal("is_default is not a bool attribute")
	}
	if !attribute.Optional || !attribute.Computed || attribute.Default != nil {
		t.Errorf("is_default must be optional and computed with no default: %+v", attribute)
	}
	if len(attribute.PlanModifiers) != 1 {
		t.Errorf("is_default must keep its state when left out, got %d plan modifiers", len(attribute.PlanModifiers))
	}
}

func TestPlannedNotDefault(t *testing.T) {
	isDefault := policy(1, "org_default", true)
	notDefault := policy(2, "org_default", false)
	for name, tt := range map[string]struct {
		planned types.Bool
		policy  apiclient.OnCallPolicy
		want    bool
	}{
		"false, made the default by the API": {types.BoolValue(false), isDefault, true},
		"false, not the default":             {types.BoolValue(false), notDefault, false},
		"true, the default":                  {types.BoolValue(true), isDefault, false},
		"left out, made the default":         {types.BoolUnknown(), isDefault, false},
		"null, the default":                  {types.BoolNull(), isDefault, false},
	} {
		if got := plannedNotDefault(tt.planned, &tt.policy); got != tt.want {
			t.Errorf("%s: plannedNotDefault = %v, want %v", name, got, tt.want)
		}
	}
}
