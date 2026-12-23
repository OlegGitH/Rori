package state

import (
	"context"
	"errors"
	"testing"
)

func TestRequireOrganizationRefusesTheBootstrapFallback(t *testing.T) {
	t.Cleanup(func() { RequireOrganization(false) })
	ctx := context.Background()
	if OrganizationID(ctx) != BootstrapOrganizationID || OrganizationBound(ctx) {
		t.Fatal("an unbound context must fall back to the bootstrap organization by default")
	}
	RequireOrganization(true)
	if OrganizationID(ctx) != "" || OrganizationID(WithOrganization(ctx, "  ")) != "" {
		t.Fatal("strict mode fell back to the bootstrap organization")
	}
	bound := WithOrganization(ctx, "org_a")
	if OrganizationID(bound) != "org_a" || !OrganizationBound(bound) {
		t.Fatal("strict mode lost an explicit organization")
	}
	if err := bindOrganization(ctx, nil); !errors.Is(err, ErrNoOrganization) {
		t.Fatal("an unbound transaction was allowed:", err)
	}
}
