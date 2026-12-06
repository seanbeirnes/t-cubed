package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres on Railway sleeps with the web service and takes ~1–10 s to accept
// connections after waking, so startup waits for it instead of failing fast.
const (
	dbReadyBudget         = 30 * time.Second
	dbRetryInitialBackoff = 250 * time.Millisecond
	dbRetryMaxBackoff     = 4 * time.Second
	dbPingTimeout         = 5 * time.Second
)

type retryPolicy struct {
	budget         time.Duration
	initialBackoff time.Duration
	maxBackoff     time.Duration
	attemptTimeout time.Duration
}

var dbReadyPolicy = retryPolicy{
	budget:         dbReadyBudget,
	initialBackoff: dbRetryInitialBackoff,
	maxBackoff:     dbRetryMaxBackoff,
	attemptTimeout: dbPingTimeout,
}

type pinger interface {
	Ping(ctx context.Context) error
}

func connectDB(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	// pgx keeps a connect running after its Ping times out, holding a pool slot
	// for up to its 2 min default, which would starve later attempts.
	config.ConnConfig.ConnectTimeout = dbPingTimeout
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := waitForDB(ctx, pool, dbReadyPolicy); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func waitForDB(ctx context.Context, db pinger, policy retryPolicy) error {
	ctx, cancel := context.WithTimeout(ctx, policy.budget)
	defer cancel()

	start := time.Now()
	deadline, _ := ctx.Deadline()
	var lastErr error
	giveUp := func(attempt int) error {
		elapsed := time.Since(start).Round(time.Millisecond)
		return fmt.Errorf("wait for database: gave up after %d attempts in %s: %w", attempt, elapsed, lastErr)
	}

	backoff := policy.initialBackoff
	for attempt := 1; ; attempt++ {
		err := pingOnce(ctx, db, policy.attemptTimeout)
		if err == nil {
			if attempt > 1 {
				slog.Info("Database ready", "attempt", attempt)
			}
			return nil
		}
		// A timed-out attempt only says "context deadline exceeded"; an earlier
		// dial error is the more useful cause to report.
		if lastErr == nil || !isContextError(err) {
			lastErr = err
		}

		if time.Until(deadline) <= backoff {
			slog.Warn("Database not ready, giving up", "attempt", attempt, "error", err)
			return giveUp(attempt)
		}
		slog.Warn("Database not ready", "attempt", attempt, "error", err, "retry_in", backoff.String())

		select {
		case <-ctx.Done():
			return giveUp(attempt)
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, policy.maxBackoff)
	}
}

func isContextError(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func pingOnce(ctx context.Context, db pinger, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return db.Ping(ctx)
}
