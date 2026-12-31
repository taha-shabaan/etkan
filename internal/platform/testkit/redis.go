package testkit

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// TestRedis wraps a connected Redis client and isolated key prefix for integration tests.
type TestRedis struct {
	Client *redis.Client
	Prefix string
}

// Key prefixes k with this test's isolated namespace so parallel tests never collide.
func (tr *TestRedis) Key(k string) string {
	return tr.Prefix + k
}

// OpenTestRedis connects to TEST_REDIS_URL, verifies connectivity via PING,
// assigns an isolated key prefix, and deletes matching keys on test cleanup.
// If TEST_REDIS_URL is unset, the calling test is skipped cleanly.
func OpenTestRedis(t *testing.T) *TestRedis {
	t.Helper()

	rawURL := os.Getenv("TEST_REDIS_URL")
	if rawURL == "" {
		t.Skip("TEST_REDIS_URL not set; skipping Redis integration test")
	}

	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		t.Fatalf("parse TEST_REDIS_URL: %v", err)
	}

	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Fatalf("ping test redis: %v", err)
	}

	prefix := "etkan_test:" + uuid.New().String()[:12] + ":"

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()

		var cursor uint64
		for {
			keys, next, err := client.Scan(cleanCtx, cursor, prefix+"*", 100).Result()
			if err != nil {
				break
			}
			if len(keys) > 0 {
				_ = client.Del(cleanCtx, keys...).Err()
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
		_ = client.Close()
	})

	return &TestRedis{
		Client: client,
		Prefix: prefix,
	}
}
