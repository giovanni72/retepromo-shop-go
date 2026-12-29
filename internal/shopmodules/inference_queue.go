package shopmodules

import (
	"context"
	"slices"
	"sync"
	"time"
)

// A node can serve independent local backends. Reserve capacity on each
// backend for storefronts even during a burst of central previews.
type inferenceQueue struct {
	sync.Mutex
	stats                      map[string]InferenceStats
	lanes                      map[string]*inferenceLane
	active                     map[string]int
	running, previews, waiting int
	turn                       uint64
}
type inferenceLane struct {
	running int
	last    uint64
	pending []*inferenceJob
}
type inferenceJob struct {
	scope, backend string
	preview        bool
	parallel       int
	ready          chan struct{}
	started        bool
}

func newInferenceQueue() *inferenceQueue {
	return &inferenceQueue{stats: make(map[string]InferenceStats), lanes: make(map[string]*inferenceLane), active: make(map[string]int)}
}

func (q *inferenceQueue) acquire(ctx context.Context, in AIInput) (func(), bool) {
	p := in.Policy.Defaults()
	j := &inferenceJob{scope: in.Scope, backend: p.Backend, parallel: p.Parallel, preview: in.Search == nil && in.Conversation == nil, ready: make(chan struct{})}
	wait, cancel := context.WithTimeout(ctx, time.Duration(p.Wait)*time.Second)
	defer cancel()
	q.Lock()
	lane := q.lanes[j.scope]
	if q.waiting >= 512 || lane != nil && len(lane.pending) >= p.Queue {
		q.Unlock()
		return nil, false
	}
	if lane == nil {
		lane = &inferenceLane{last: q.turn}
		q.lanes[j.scope] = lane
	}
	lane.pending = append(lane.pending, j)
	q.waiting++
	q.dispatch()
	q.Unlock()
	release := func() {
		q.Lock()
		defer q.Unlock()
		if j.started {
			lane.running--
			q.running--
			q.active[j.backend]--
			if q.active[j.backend] == 0 {
				delete(q.active, j.backend)
			}
			if j.preview {
				q.previews--
			}
		} else {
			i := slices.Index(lane.pending, j)
			lane.pending = slices.Delete(lane.pending, i, i+1)
			q.waiting--
		}
		if lane.running == 0 && len(lane.pending) == 0 {
			delete(q.lanes, j.scope)
		}
		q.dispatch()
	}
	select {
	case <-j.ready:
		if wait.Err() == nil {
			return release, true
		}
	case <-wait.Done():
	}
	release()
	return nil, false
}

func (q *inferenceQueue) dispatch() {
	for q.running < 64 && q.waiting > 0 {
		var next *inferenceJob
		var lane *inferenceLane
		var index int
		for _, l := range q.lanes {
			for i, j := range l.pending {
				if l.running >= j.parallel || q.active[j.backend] >= 16 || j.preview && q.previews >= 4 {
					continue
				}
				if next == nil || next.preview && !j.preview || next.preview == j.preview && l.last < lane.last {
					next, lane, index = j, l, i
				}
				if !j.preview {
					break
				}
			}
		}
		if next == nil {
			return
		}
		q.turn++
		lane.last = q.turn
		lane.pending = slices.Delete(lane.pending, index, index+1)
		lane.running++
		q.waiting--
		q.running++
		q.active[next.backend]++
		if next.preview {
			q.previews++
		}
		next.started = true
		close(next.ready)
	}
}
