package odpkg

import (
	"context"
	"errors"
	"testing"
	"time"
)

// lateTimer is a context whose deadline has passed but whose Err is still
// nil, as a context.WithTimeout's is until its timer has run.
type lateTimer struct{ context.Context }

func (lateTimer) Deadline() (time.Time, bool) { return time.Now().Add(-time.Second), true }

// PBKDF2 stops once its context's deadline has passed, though the
// context's Err does not say so yet.
func TestPBKDF2StopsAtDeadline(t *testing.T) {
	_, err := pbkdf2SHA1(lateTimer{context.Background()}, []byte("pw"), []byte("salt"), 1<<20, 32)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v, want context.DeadlineExceeded", err)
	}
}
