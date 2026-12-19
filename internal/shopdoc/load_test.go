package shopdoc

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// Run one case per process to measure resident memory independently.
func TestDocumentLoad(t *testing.T) {
	if os.Getenv("SHOPDOC_LOAD") != "1" {
		t.Skip("opt-in rendering load")
	}
	for _, rows := range []int{1, 60} {
		t.Run(fmt.Sprintf("rows%d", rows), func(t *testing.T) {
			const count = 400
			d := sample(rows)
			for range 10 {
				if _, err := d.PDF(); err != nil {
					t.Fatal(err)
				}
			}
			samples := make([]time.Duration, count)
			workers := runtime.GOMAXPROCS(0)
			var wg sync.WaitGroup
			start := time.Now()
			for i := range workers {
				wg.Go(func() {
					for j := i; j < count; j += workers {
						before := time.Now()
						data, err := d.PDF()
						samples[j] = time.Since(before)
						if err != nil || len(data) == 0 {
							t.Errorf("render %d: %v", j, err)
						}
					}
				})
			}
			wg.Wait()
			elapsed := time.Since(start)
			slices.Sort(samples)
			t.Logf("rows=%d n=%d workers=%d rate=%.2f/s p50=%v p95=%v p99=%v", rows, count, workers, count/elapsed.Seconds(), samples[count/2-1], samples[count*95/100-1], samples[count*99/100-1])
		})
	}
}
