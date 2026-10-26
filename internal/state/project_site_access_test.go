package state

import "testing"

func TestProjectSiteAccessValidation(t *testing.T) {
	yes := true
	valid := ProjectSiteAccessInput{RequireAuth: &yes, Version: 0, OperationKey: "test"}
	if ValidateProjectSiteAccess(valid) != nil {
		t.Fatal("valid rejected")
	}
	for _, in := range []ProjectSiteAccessInput{{Version: 0, OperationKey: "test"}, {RequireAuth: &yes, Version: -1, OperationKey: "test"}, {RequireAuth: &yes, Version: 0}} {
		if ValidateProjectSiteAccess(in) == nil {
			t.Fatal("invalid accepted")
		}
	}
}
