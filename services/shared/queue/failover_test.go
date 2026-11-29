package queue_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"axiaops.io/shared/queue"
)

// fakeQueue is an in-memory Queue. Dequeue blocks like the real backends:
// blockForever mimics sync (waits for ctx), otherwise it pops from jobs.
type fakeQueue struct {
	name         string
	jobs         chan queue.ScanJob
	blockForever bool
	enqueued     atomic.Int32
	closed       atomic.Bool
}

func newFake(name string, blockForever bool) *fakeQueue {
	return &fakeQueue{name: name, jobs: make(chan queue.ScanJob, 8), blockForever: blockForever}
}

func (f *fakeQueue) Enqueue(_ context.Context, job queue.ScanJob) error {
	f.enqueued.Add(1)
	if !f.blockForever {
		f.jobs <- job
	}
	return nil
}

func (f *fakeQueue) Dequeue(ctx context.Context) (queue.ScanJob, error) {
	if f.blockForever {
		<-ctx.Done()
		return queue.ScanJob{}, ctx.Err()
	}
	select {
	case j := <-f.jobs:
		return j, nil
	case <-ctx.Done():
		return queue.ScanJob{}, ctx.Err()
	}
}

func (f *fakeQueue) Close() error { f.closed.Store(true); return nil }

const fast = 5 * time.Millisecond

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestFailover_StaysOnFallbackWhileRedisDown(t *testing.T) {
	fallback := newFake("sync", true)
	var attempts atomic.Int32
	q := queue.NewFailoverForTest(fallback, func() (queue.Queue, error) {
		attempts.Add(1)
		return nil, errors.New("connection refused")
	}, fast, 2*fast)
	defer func() { _ = q.Close() }()

	waitFor(t, "several recovery attempts", func() bool { return attempts.Load() >= 3 })
	if err := q.Enqueue(context.Background(), testJob); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if fallback.enqueued.Load() != 1 {
		t.Fatalf("job should go to the fallback while Redis is down, got %d", fallback.enqueued.Load())
	}
}

// The reported bug: ingestion lost the startup race, sat on sync forever, and
// a job the api had LPUSHed into Redis was never consumed. A Dequeue that is
// already blocked on sync must be woken by the recovery and drain Redis.
func TestFailover_BlockedDequeueMovesToRedisAndDrainsParkedJob(t *testing.T) {
	fallback := newFake("sync", true)
	primary := newFake("redis", false)
	primary.jobs <- testJob // parked by the api before ingestion recovered

	var up atomic.Bool
	q := queue.NewFailoverForTest(fallback, func() (queue.Queue, error) {
		if !up.Load() {
			return nil, errors.New("connection refused")
		}
		return primary, nil
	}, fast, 2*fast)
	defer func() { _ = q.Close() }()

	type result struct {
		job queue.ScanJob
		err error
	}
	got := make(chan result, 1)
	go func() {
		j, err := q.Dequeue(context.Background())
		got <- result{j, err}
	}()

	time.Sleep(10 * fast) // Dequeue is now parked on the sync fallback
	select {
	case r := <-got:
		t.Fatalf("Dequeue returned before Redis recovered: %+v", r)
	default:
	}

	up.Store(true)
	select {
	case r := <-got:
		if r.err != nil {
			t.Fatalf("Dequeue: %v", r.err)
		}
		if r.job.AccountID != testJob.AccountID {
			t.Errorf("got %+v, want %+v", r.job, testJob)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Dequeue never moved to Redis after recovery")
	}
}

func TestFailover_EnqueueUsesRedisAfterRecovery(t *testing.T) {
	fallback := newFake("sync", true)
	primary := newFake("redis", false)
	q := queue.NewFailoverForTest(fallback, func() (queue.Queue, error) { return primary, nil }, fast, 2*fast)
	defer func() { _ = q.Close() }()

	waitFor(t, "swap to redis", func() bool {
		_ = q.Enqueue(context.Background(), testJob)
		return primary.enqueued.Load() > 0
	})
}

func TestFailover_CallerCancelStillStopsDequeue(t *testing.T) {
	q := queue.NewFailoverForTest(newFake("sync", true), func() (queue.Queue, error) {
		return nil, errors.New("down")
	}, fast, 2*fast)
	defer func() { _ = q.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := q.Dequeue(ctx); err == nil {
		t.Fatal("expected the caller's cancellation to end Dequeue")
	}
}

func TestFailover_CloseStopsRecoveryAndClosesActive(t *testing.T) {
	fallback := newFake("sync", true)
	var attempts atomic.Int32
	q := queue.NewFailoverForTest(fallback, func() (queue.Queue, error) {
		attempts.Add(1)
		return nil, errors.New("down")
	}, fast, 2*fast)

	waitFor(t, "first attempt", func() bool { return attempts.Load() >= 1 })
	if err := q.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !fallback.closed.Load() {
		t.Error("Close should close the active backend")
	}
	n := attempts.Load()
	time.Sleep(10 * fast)
	if attempts.Load() != n {
		t.Error("recovery loop kept retrying after Close")
	}
}
