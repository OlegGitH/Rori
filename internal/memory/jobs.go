package memory

import (
	"context"
	"slices"
	"sort"
	"sync"

	"github.com/OlegGitH/Rori/internal/domain"
)

// Jobs is the replaceable, process-local V0.1 job repository.
type Jobs struct {
	mu   sync.RWMutex
	jobs map[string]domain.Job
}

func NewJobs() *Jobs { return &Jobs{jobs: make(map[string]domain.Job)} }

func (s *Jobs) Save(_ context.Context, job domain.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = clone(job)
	return nil
}

func (s *Jobs) List() []domain.Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	jobs := make([]domain.Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		jobs = append(jobs, clone(job))
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].CreatedAt.Before(jobs[j].CreatedAt) })
	return jobs
}

func clone(j domain.Job) domain.Job {
	j.SuccessCriteria = slices.Clone(j.SuccessCriteria)
	j.AllowedTools = slices.Clone(j.AllowedTools)
	if j.Result != nil {
		r := *j.Result
		r.Findings = slices.Clone(r.Findings)
		r.Evidence = slices.Clone(r.Evidence)
		r.Uncertainties = slices.Clone(r.Uncertainties)
		r.FollowUps = slices.Clone(r.FollowUps)
		j.Result = &r
	}
	return j
}
