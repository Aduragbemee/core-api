package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Aduragbemee/core-api/internal/config"
	"github.com/redis/go-redis/v9"
)

type Client struct {
	rdb *redis.Client
}

func New(cfg *config.Config) *Client {
	if cfg.RedisAddr == "" {
		return &Client{}
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddr,
		Password:     cfg.RedisPassword,
		DB:           cfg.RedisDB,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	return &Client{rdb: rdb}
}

func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Ping(ctx).Err()
}

func (c *Client) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

func (c *Client) GetJSON(ctx context.Context, key string, dest any) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, nil
	}
	val, err := c.rdb.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(val, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, b, ttl).Err()
}

func (c *Client) Delete(ctx context.Context, keys ...string) error {
	if c == nil || c.rdb == nil || len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

// AllowRateLimit increments a fixed-window counter and returns whether the request is allowed.
func (c *Client) AllowRateLimit(ctx context.Context, key string, limit int, window time.Duration) (bool, int64, error) {
	if c == nil || c.rdb == nil || limit <= 0 {
		return true, 0, nil
	}
	fullKey := fmt.Sprintf("rl:%s", key)
	count, err := c.rdb.Incr(ctx, fullKey).Result()
	if err != nil {
		// Fail open if Redis is temporarily unavailable
		return true, 0, err
	}
	if count == 1 {
		_ = c.rdb.Expire(ctx, fullKey, window).Err()
	}
	return count <= int64(limit), count, nil
}
