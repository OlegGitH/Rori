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
