// Package ratelimit provides Redis-based sliding window rate limiting.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter enforces rate limits using a Redis sliding window.
type Limiter struct {
	client *redis.Client
}

// NewLimiter creates a new rate limiter backed by Redis.
func NewLimiter(client *redis.Client) *Limiter {
	return &Limiter{client: client}
}

// Config defines a rate limit rule.
type Config struct {
	Max    int
	Window time.Duration
}

// Result carries the outcome of a rate limit check.
type Result struct {
	Allowed   bool
	Remaining int
	RetryAt   time.Time
}

// Allow checks whether the given key is within the rate limit.
// It uses a Redis sorted-set sliding window.
func (l *Limiter) Allow(ctx context.Context, key string, cfg Config) (Result, error) {
	now := time.Now()
	windowStart := now.Add(-cfg.Window)
	nowUnix := float64(now.UnixNano())

	pipe := l.client.Pipeline()

	pipe.ZRemRangeByScore(ctx, key, "-inf", fmt.Sprintf("%f", float64(windowStart.UnixNano())))
	countCmd := pipe.ZCard(ctx, key)
	pipe.ZAdd(ctx, key, redis.Z{Score: nowUnix, Member: fmt.Sprintf("%d", now.UnixNano())})
	pipe.Expire(ctx, key, cfg.Window+time.Second)

	if _, err := pipe.Exec(ctx); err != nil {
		return Result{}, fmt.Errorf("rate limit check: %w", err)
	}

	count := countCmd.Val()
	if count >= int64(cfg.Max) {
		return Result{
			Allowed:   false,
			Remaining: 0,
			RetryAt:   now.Add(cfg.Window),
		}, nil
	}

	return Result{
		Allowed:   true,
		Remaining: cfg.Max - int(count) - 1,
	}, nil
}
