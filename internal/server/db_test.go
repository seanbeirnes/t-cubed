package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var (
	errRefused = errors.New("connect: connection refused")
	errStall   = errors.New("stall until the attempt times out")
)

// scriptedPinger returns responses in order and repeats the last one.
// errStall blocks until ctx is done, like a dial to a peer that never answers.
type scriptedPinger struct {
	responses []error
	calls     int
}

func (p *scriptedPinger) Ping(ctx context.Context) error {
	resp := p.responses[min(p.calls, len(p.responses)-1)]
	p.calls++
	if resp == errStall {
		<-ctx.Done()
		return ctx.Err()
	}
	return resp
}

func TestWaitForDB(t *testing.T) {
	policy := retryPolicy{
		budget:         200 * time.Millisecond,
		initialBackoff: time.Millisecond,
		maxBackoff:     4 * time.Millisecond,
		attemptTimeout: 20 * time.Millisecond,
	}

	tests := []struct {
		name      string
		responses []error
		wantErr   error
		wantCalls int
	}{
		{name: "ready immediately", responses: []error{nil}, wantCalls: 1},
		{name: "ready after retries", responses: []error{errRefused, errRefused, errRefused, nil}, wantCalls: 4},
		{name: "never ready", responses: []error{errRefused}, wantErr: errRefused},
		{name: "refused then stalls keeps the dial error", responses: []error{errRefused, errStall}, wantErr: errRefused},
		{name: "only stalls", responses: []error{errStall}, wantErr: context.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &scriptedPinger{responses: tt.responses}
			start := time.Now()
			err := waitForDB(context.Background(), db, policy)
			elapsed := time.Since(start)

			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if db.calls != tt.wantCalls {
					t.Fatalf("calls = %d, want %d", db.calls, tt.wantCalls)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want it to wrap %v", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), "gave up after") {
				t.Fatalf("err = %q, want it to say how many attempts were made", err)
			}
			if db.calls < 2 {
				t.Fatalf("calls = %d, want retries before giving up", db.calls)
			}
			if elapsed > policy.budget+50*time.Millisecond {
				t.Fatalf("took %s, budget is %s", elapsed, policy.budget)
			}
		})
	}
}
