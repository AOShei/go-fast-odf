package argon2

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
)

// lateTimer is a context whose deadline has passed but whose Err is still
// nil, as a context.WithTimeout's is until its timer has run.
type lateTimer struct{ context.Context }

func (lateTimer) Deadline() (time.Time, bool) { return time.Now().Add(-time.Second), true }

// doneAfter is a context whose Err turns to Canceled at its n-th call.
type doneAfter struct {
	context.Context
	n int
}

func (c *doneAfter) Err() error {
	if c.n--; c.n < 0 {
		return context.Canceled
	}
	return nil
}

// allocated returns the bytes f allocates.
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// A derivation whose context is done stops before it has allocated its
// memory: it looks at the context before each chunk it allocates, not
// only once all of it is allocated.
func TestStopsBeforeAllocating(t *testing.T) {
	const memory = 64 << 10 // KiB: 64 MiB
	for _, n := range []int{0, 1, 3} {
		var err error
		ctx := &doneAfter{context.Background(), n}
		got := allocated(func() {
			_, err = IDKeyContext(ctx, []byte("pw"), make([]byte, 16), nil, nil, 1, memory, 1, 32)
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("done after %d looks: %v, want context.Canceled", n, err)
		}
		// n chunks of 1 MiB, and change.
		if limit := uint64(n+1) << 20; got > limit {
			t.Errorf("done after %d looks: %d bytes allocated, want at most %d", n, got, limit)
		}
	}
}

// A derivation stops once its context's deadline has passed, though the
// context's Err does not say so yet.
func TestStopsAtDeadline(t *testing.T) {
	var err error
	got := allocated(func() {
		_, err = IDKeyContext(lateTimer{context.Background()}, []byte("pw"), make([]byte, 16), nil, nil, 1, 8<<10, 1, 32)
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v, want context.DeadlineExceeded", err)
	}
	if got > 1<<20 {
		t.Errorf("%d bytes allocated, want at most 1 MiB", got)
	}
}
