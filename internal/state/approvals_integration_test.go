package state

import (
	"context"
	"errors"
	"testing"
)

// An upgraded installation may hold a pending proposal for a resource this
// version cannot act on. Approving it would record consent nothing validates.
func TestIntegrationUnknownApprovalResourceCanOnlyBeDenied(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	id := ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO approvals(id,organization_id,requested_by,action,resource_type,resource_id,proposal,proposal_hash,operation_key,policy,risk_score,blast_radius,justification)
	 VALUES($1,$2,'owner','other.apply','other','x','{}',repeat('0',64),$1,'POL-OTHER-01',50,'x','x')`, id, BootstrapOrganizationID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideApproval(ctx, id, "approve"); !errors.Is(err, ErrConflict) {
		t.Fatalf("an unknown resource was approved: %v", err)
	}
	denied, err := s.DecideApproval(ctx, id, "deny")
	if err != nil || denied.Status != "denied" {
		t.Fatalf("denied=%+v err=%v", denied, err)
	}
}
