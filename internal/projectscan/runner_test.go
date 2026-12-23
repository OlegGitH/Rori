package projectscan

import (
	"context"
	"errors"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
)

type fakeRepository struct {
	claims      int
	scans       int
	finishes    int
	fail        error
	cancel      context.CancelFunc
	resultError string
}

func (f *fakeRepository) ClaimProjectScan(context.Context) (*state.ProjectScanClaim, error) {
	f.claims++
	if f.claims > 1 {
		return nil, nil
	}
	return &state.ProjectScanClaim{ScanID: "s1", ProjectScanConfig: state.ProjectScanConfig{ProjectIDs: []string{"p1", "p2"}}}, nil
}
func (f *fakeRepository) ScanProject(ctx context.Context, c state.ProjectScanClaim, id string) (state.ProjectScanObservation, error) {
	f.scans++
	if f.cancel != nil {
		f.cancel()
		return state.ProjectScanObservation{}, ctx.Err()
	}
	return state.ProjectScanObservation{ProjectID: id, Status: "healthy"}, f.fail
}
func (f *fakeRepository) FinishProjectScan(_ context.Context, c state.ProjectScanClaim, p []state.ProjectScanObservation, err string) error {
	f.finishes++
	f.resultError = err
	return nil
}

func TestTickScansSelectedProjects(t *testing.T) {
	f := &fakeRepository{}
	if err := Tick(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if f.scans != 2 || f.finishes != 1 || f.claims != 2 {
		t.Fatalf("%+v", f)
	}
}
func TestOutageLeavesClaimForRecovery(t *testing.T) {
	f := &fakeRepository{fail: errors.New("database offline")}
	if err := Tick(context.Background(), f); err == nil {
		t.Fatal("outage ignored")
	}
	if f.finishes != 0 {
		t.Fatal("outage finalized as project failure")
	}
}
func TestCancellationLeavesClaimForRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fakeRepository{cancel: cancel}
	if err := Tick(ctx, f); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	if f.finishes != 0 {
		t.Fatal("canceled scan finalized")
	}
}
func TestUnavailableProjectProducesSavedFailure(t *testing.T) {
	f := &fakeRepository{fail: state.ErrNotFound}
	if err := Tick(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if f.finishes != 1 || f.resultError == "" {
		t.Fatal("missing project not reported")
	}
}

type endlessRepository struct{ fakeRepository }

func (f *endlessRepository) ClaimProjectScan(context.Context) (*state.ProjectScanClaim, error) {
	f.claims++
	return &state.ProjectScanClaim{}, nil
}
func TestTickBoundsWork(t *testing.T) {
	f := &endlessRepository{}
	if err := Tick(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if f.claims != 4 {
		t.Fatalf("claimed %d", f.claims)
	}
}
