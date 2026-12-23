package domain

import "testing"

func TestJobLifecycle(t *testing.T) {
	j := Job{Status: Planned}
	if err := j.Transition(Completed); err == nil {
		t.Fatal("planned job completed without execution")
	}
	for _, status := range []JobStatus{Queued, Running, Completed} {
		if err := j.Transition(status); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.Transition(Running); err == nil {
		t.Fatal("completed job restarted")
	}
}
