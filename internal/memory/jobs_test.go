package memory

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
)

func TestJobsSortOverwriteAndDeepClone(t *testing.T) {
	store := NewJobs()
	first := domain.Job{ID: "later", CreatedAt: time.Unix(20, 0), SuccessCriteria: []string{"original"}, AllowedTools: []string{"read"}, Result: &domain.Report{Summary: "done", Findings: []string{"finding"}, Evidence: []string{"evidence"}, Uncertainties: []string{}, FollowUps: []string{"follow"}}}
	second := domain.Job{ID: "earlier", CreatedAt: time.Unix(10, 0), SuccessCriteria: []string{}, AllowedTools: []string{}}
	if err := store.Save(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), second); err != nil {
		t.Fatal(err)
	}

	first.SuccessCriteria[0] = "mutated source"
	first.Result.Findings[0] = "mutated source"
	listed := store.List()
	if len(listed) != 2 || listed[0].ID != "earlier" || listed[1].ID != "later" {
		t.Fatalf("list order = %+v", listed)
	}
	if listed[1].SuccessCriteria[0] != "original" || listed[1].Result.Findings[0] != "finding" {
		t.Fatal("Save retained caller-owned slices")
	}
	listed[1].AllowedTools[0] = "mutated result"
	listed[1].Result.Evidence[0] = "mutated result"
	again := store.List()[1]
	if again.AllowedTools[0] != "read" || again.Result.Evidence[0] != "evidence" {
		t.Fatal("List exposed repository-owned slices")
	}

	first.Status = domain.Completed
	if err := store.Save(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if got := store.List(); len(got) != 2 || got[1].Status != domain.Completed {
		t.Fatalf("overwrite = %+v", got)
	}
}

func TestJobsConcurrentAccess(t *testing.T) {
	store := NewJobs()
	var group sync.WaitGroup
	for i := 0; i < 40; i++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			_ = store.Save(context.Background(), domain.Job{ID: fmt.Sprintf("job-%02d", index), CreatedAt: time.Unix(int64(index), 0)})
			_ = store.List()
		}(i)
	}
	group.Wait()
	if got := len(store.List()); got != 40 {
		t.Fatalf("jobs = %d; want 40", got)
	}
}
