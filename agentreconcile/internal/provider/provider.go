package provider

import (
	"agentreconcile/internal/domain"
	"context"
)

type Adapter interface {
	Capabilities() domain.Capabilities
	Execute(context.Context, domain.Operation, string) domain.Execution
	Verify(context.Context, domain.Operation, []domain.Attempt) domain.Evidence
}

// Typed is implemented by adapters that accept operation types other than
// ticket.create.
type Typed interface{ OperationTypes() []string }

// Accepts reports whether the adapter handles the operation type. An adapter
// that does not implement Typed handles ticket.create only.
func Accepts(a Adapter, kind string) bool {
	types := []string{domain.TicketCreate}
	if t, ok := a.(Typed); ok {
		types = t.OperationTypes()
	}
	for _, t := range types {
		if t == kind {
			return true
		}
	}
	return false
}
