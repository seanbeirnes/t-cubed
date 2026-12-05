package server

import (
	"context"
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

// retryPolicy bounds a retry loop with capped exponential backoff.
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

// pinger is the part of *pgxpool.Pool that waitForDB needs.
type pinger interface {
	Ping(ctx context.Context) error
}

// connectDB creates a connection pool for databaseURL and blocks until the
// database accepts connections or dbReadyBudget runs out.
func connectDB(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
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

// waitForDB pings db until it succeeds, retrying with exponential backoff
// until policy.budget is spent. The returned error wraps the last ping error.
func waitForDB(ctx context.Context, db pinger, policy retryPolicy) error {
	ctx, cancel := context.WithTimeout(ctx, policy.budget)
	defer cancel()

	backoff := policy.initialBackoff
	for attempt := 1; ; attempt++ {
		err := pingOnce(ctx, db, policy.attemptTimeout)
		if err == nil {
			if attempt > 1 {
				slog.Info("Database ready", "attempt", attempt)
			}
			return nil
		}
		slog.Warn("Database not ready", "attempt", attempt, "error", err, "retry_in", backoff.String())

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for database: gave up after %d attempts in %s: %w", attempt, policy.budget, err)
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, policy.maxBackoff)
	}
}

func pingOnce(ctx context.Context, db pinger, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return db.Ping(ctx)
}
