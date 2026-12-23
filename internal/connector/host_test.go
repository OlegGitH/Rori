package connector

import (
	"sync"
	"testing"
)

func TestHostReferenceIsStableAcrossConcurrentStandbys(t *testing.T) {
	home := t.TempDir()
	var wg sync.WaitGroup
	values := make(chan string, 16)
	failures := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := localHostReference(home)
			if err != nil {
				failures <- err
			} else {
				values <- v
			}
		}()
	}
	wg.Wait()
	close(values)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	want := ""
	for v := range values {
		if want == "" {
			want = v
		}
		if v != want {
			t.Fatal("different host references for the same OS profile")
		}
	}
}
