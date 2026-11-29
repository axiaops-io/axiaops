package queue

import "time"

// NewFailoverForTest exposes the recovery wrapper to black-box tests with
// injectable backends and timing.
func NewFailoverForTest(fallback Queue, connect func() (Queue, error), interval, maxInterval time.Duration) Queue {
	return newFailover(fallback, connect, interval, maxInterval)
}
