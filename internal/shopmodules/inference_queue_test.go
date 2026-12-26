package shopmodules

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func testInput(id int) AIInput {
	p := InferencePolicy{}.Defaults()
	p.Parallel = 1
	p.Queue = 2
	return AIInput{Scope: fmt.Sprintf("shop_%024x", id), Model: Qwen4, Policy: p, Search: &SearchInput{Query: "borse"}}
}

func waitJobs(t *testing.T, q *inferenceQueue, n int) {
	t.Helper()
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		q.Lock()
		count := q.waiting
		q.Unlock()
		if count == n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("coda inattesa")
}

func TestInferenceIsolationAndStorePriority(t *testing.T) {
	q := newInferenceQueue()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	a, b := testInput(1), testInput(2)
	preview := a
	preview.Search = nil
	release, ok := q.acquire(ctx, a)
	if !ok {
		t.Fatal("first")
	}
	results := make(chan bool, 2)
	submit := func(in AIInput) {
		done, accepted := q.acquire(ctx, in)
		if !accepted {
			t.Error("unexpected rejection")
			return
		}
		results <- in.Search != nil
		done()
	}
	go submit(preview)
	waitJobs(t, q, 1)
	go submit(a)
	waitJobs(t, q, 2)
	if _, ok = q.acquire(ctx, a); ok {
		t.Fatal("overflow")
	}
	other, ok := q.acquire(ctx, b)
	if !ok {
		t.Fatal("blocked neighbor")
	}
	other()
	release()
	for _, want := range []bool{true, false} {
		select {
		case got := <-results:
			if got != want {
				t.Fatal("priority")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestInferenceQueueCancellation(t *testing.T) {
	q := newInferenceQueue()
	a := testInput(1)
	release, _ := q.acquire(t.Context(), a)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := q.acquire(ctx, a); ok {
		t.Fatal("canceled")
	}
	release()
	if len(q.lanes) != 0 || len(q.active) != 0 || q.waiting != 0 || q.running != 0 {
		t.Fatal("leak")
	}
}

func TestInferenceBackendRotation(t *testing.T) {
	q := newInferenceQueue()
	var active []func()
	for i := range 16 {
		done, ok := q.acquire(t.Context(), testInput(i))
		if !ok {
			t.Fatal(i)
		}
		active = append(active, done)
	}
	own := testInput(18)
	own.Policy.Backend = "private"
	done, ok := q.acquire(t.Context(), own)
	if !ok {
		t.Fatal("dedicated backend")
	}
	done()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	order := make(chan int, 3)
	for i, id := range []int{20, 20, 21} {
		go func() {
			done, ok := q.acquire(ctx, testInput(id))
			if ok {
				order <- id
				done()
			}
		}()
		waitJobs(t, q, i+1)
	}
	active[0]()
	var first int
	for i := range 3 {
		select {
		case id := <-order:
			if i == 0 {
				first = id
			}
			if i == 1 && first == id {
				t.Fatal("starved neighbor")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	for _, release := range active[1:] {
		release()
	}
}

func TestWorkerDoesNotBlockOtherStores(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "ai-sock-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := dir + "/w"
	token := strings.Repeat("a", 64)
	d := Descriptor{ID: Assistant, Capability: Inference, Protocol: Protocol, Version: "1.3.0"}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	a, b := testInput(1), testInput(2)
	a.Search = nil
	go func() {
		done <- ServeAI(ctx, socket, token, d, func(ctx context.Context, in AIInput) (AIOutput, error) {
			if in.Scope == a.Scope {
				close(started)
				<-ctx.Done()
				return AIOutput{}, ctx.Err()
			}
			return AIOutput{Filters: &SearchFilters{Available: true}, InputTokens: 10, OutputTokens: 5}, nil
		})
	}()
	c := AIClient{d, token, unixClient(socket, 4*time.Second)}
	for c.Ready(ctx) != nil {
		select {
		case err := <-done:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	first := make(chan error, 1)
	go func() { _, e := c.Generate(ctx, a); first <- e }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, model := range []string{Qwen4, Mistral} {
		b.Model = model
		if _, e := c.Generate(ctx, b); e != nil {
			t.Fatal("neighbor failed", e)
		}
	}
	s, err := c.Stats(ctx, b.Scope)
	if err != nil || s.Input != 20 || s.Output != 10 || s.Completed != 2 || s.Last != "ok" {
		t.Fatal(s, err)
	}
	other, err := c.Stats(ctx, a.Scope)
	if err != nil || other.Running != 1 || other.Completed != 0 || other.Input != 0 {
		t.Fatal(other, err)
	}
	cancel()
	<-first
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
