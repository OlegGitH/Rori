// Package projectscan runs bounded, read-only project watchers from durable
// configurations. Database leases coordinate concurrent API replicas.
package projectscan

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

type Repository interface {
	ClaimProjectScan(context.Context) (*state.ProjectScanClaim, error)
	ScanProject(context.Context, state.ProjectScanClaim, string) (state.ProjectScanObservation, error)
	FinishProjectScan(context.Context, state.ProjectScanClaim, []state.ProjectScanObservation, string) error
}

func Tick(ctx context.Context, store Repository) error {
	// Keep each maintenance pass bounded; remaining due scans wait for next tick.
	for i := 0; i < 4; i++ {
		claim, err := store.ClaimProjectScan(ctx)
		if err != nil || claim == nil {
			return err
		}
		if err := run(ctx, store, *claim); err != nil {
			return err
		}
	}
	return nil
}

func run(ctx context.Context, store Repository, c state.ProjectScanClaim) error {
	work, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	results := []state.ProjectScanObservation{}
	var scanError string
	for _, projectID := range c.ProjectIDs {
		result, err := store.ScanProject(work, c, projectID)
		if err != nil {
			// A canceled process or infrastructure outage leaves the lease for
			// recovery rather than claiming the project itself failed a check.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !errors.Is(err, state.ErrNotFound) {
				return fmt.Errorf("project scan %s: %w", c.ScanID, err)
			}
			scanError = "A selected project is no longer available. Review the project selection."
			break
		}
		results = append(results, result)
	}
	return store.FinishProjectScan(ctx, c, results, scanError)
}
