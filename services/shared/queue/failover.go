package queue

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// redisReconnectInterval / redisReconnectMaxInterval bound the background
// Redis recovery loop that runs after New exhausted its startup retries and
// fell back to sync. The wait starts at the interval and doubles on each
// failed attempt up to the max, so a long outage costs a handful of pings a
// minute, while a brief one (the pod-startup race) recovers within seconds.
const (
	redisReconnectInterval    = 15 * time.Second
	redisReconnectMaxInterval = 30 * time.Second
)

// failoverQueue starts on a fallback backend (sync) and swaps — once — to the
// primary (Redis) as soon as the background loop manages to connect.
//
// Why this exists: with REDIS_URL set, the api and ingestion pick their
// backend independently at startup. If ingestion loses that race it used to
// stay on sync for its whole lifetime, where Dequeue never consumes anything,
// while the api kept LPUSHing into Redis — jobs sat unconsumed with no error
// anywhere. Now the loser converges on Redis as soon as it is reachable, and
// any job parked in the list is consumed then.
type failoverQueue struct {
	mu      sync.RWMutex
	active  Queue
	swapped chan struct{} // closed exactly once, when active moves to primary

	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{} // closed when the recovery loop has exited
}

// newFailover returns a Queue that serves from fallback until connect
// succeeds. connect is retried in a goroutine; first wait is `interval`,
// doubling up to `maxInterval`.
func newFailover(fallback Queue, connect func() (Queue, error), interval, maxInterval time.Duration) *failoverQueue {
	f := &failoverQueue{
		active:  fallback,
		swapped: make(chan struct{}),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go f.recover(connect, interval, maxInterval)
	return f
}

func (f *failoverQueue) recover(connect func() (Queue, error), interval, maxInterval time.Duration) {
	defer close(f.done)
	wait := interval
	for attempt := 1; ; attempt++ {
		timer := time.NewTimer(wait)
		select {
		case <-f.stop:
			timer.Stop()
			return
		case <-timer.C:
		}
		primary, err := connect()
		if err != nil {
			slog.Debug("queue: Redis still unavailable, staying on sync", "attempt", attempt, "err", err)
			if wait *= 2; wait > maxInterval {
				wait = maxInterval
			}
			continue
		}
		// Close may have raced with a successful connect; don't leak it.
		select {
		case <-f.stop:
			_ = primary.Close()
			return
		default:
		}
		f.mu.Lock()
		f.active = primary
		f.mu.Unlock()
		close(f.swapped)
		slog.Info("queue: Redis recovered, backend switched", "backend", "redis", "attempts", attempt)
		return
	}
}

func (f *failoverQueue) current() Queue {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.active
}

func (f *failoverQueue) Enqueue(ctx context.Context, job ScanJob) error {
	return f.current().Enqueue(ctx, job)
}

// Dequeue blocks on the active backend. If the swap to primary happens while
// it is blocked on the fallback, that wait is cancelled and the call
// continues on the primary — callers (the ingestion worker) never notice.
// The fallback is only ever the one cancelled, and the sync Dequeue holds no
// job, so no work is lost by the cancellation.
func (f *failoverQueue) Dequeue(ctx context.Context) (ScanJob, error) {
	for {
		select {
		case <-f.swapped:
			return f.current().Dequeue(ctx)
		default:
		}
		dctx, cancel := context.WithCancel(ctx)
		stopWatch := make(chan struct{})
		go func() {
			select {
			case <-f.swapped:
				cancel()
			case <-stopWatch:
			}
		}()
		job, err := f.current().Dequeue(dctx)
		close(stopWatch)
		cancel()
		if err != nil && ctx.Err() == nil && isClosed(f.swapped) {
			continue // woken by the swap, not by the caller — retry on primary
		}
		return job, err
	}
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Close stops the recovery loop and closes whichever backend is active.
func (f *failoverQueue) Close() error {
	f.stopOnce.Do(func() { close(f.stop) })
	<-f.done
	return f.current().Close()
}
