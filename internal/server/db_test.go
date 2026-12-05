package server

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errRefused = errors.New("connect: connection refused")

// fakePinger fails its first failures calls with errRefused, then succeeds.
type fakePinger struct {
	failures int
	calls    int
}

func (f *fakePinger) Ping(ctx context.Context) error {
	f.calls++
	if f.calls <= f.failures {
		return errRefused
	}
	return nil
}

func TestWaitForDB(t *testing.T) {
	policy := retryPolicy{
		budget:         200 * time.Millisecond,
		initialBackoff: time.Millisecond,
		maxBackoff:     4 * time.Millisecond,
		attemptTimeout: 50 * time.Millisecond,
	}

	tests := []struct {
		name      string
		failures  int
		wantErr   bool
		wantCalls int
	}{
		{name: "ready immediately", failures: 0, wantCalls: 1},
		{name: "ready after retries", failures: 3, wantCalls: 4},
		{name: "never ready", failures: 1 << 30, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakePinger{failures: tt.failures}
			err := waitForDB(context.Background(), db, policy)

			if tt.wantErr {
				if !errors.Is(err, errRefused) {
					t.Fatalf("err = %v, want it to wrap %v", err, errRefused)
				}
				if db.calls < 2 {
					t.Fatalf("calls = %d, want retries before giving up", db.calls)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if db.calls != tt.wantCalls {
				t.Fatalf("calls = %d, want %d", db.calls, tt.wantCalls)
			}
		})
	}
}
