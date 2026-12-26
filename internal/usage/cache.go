package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var ErrCacheMiss = errors.New("usage: cache miss")

type cached struct {
	FetchedAt time.Time `json:"fetched_at"`
	Usage     Usage     `json:"usage"`
}

type Cache struct {
	Path string
}

func DefaultCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate cache dir: %w", err)
	}
	return filepath.Join(dir, "agentctl", "usage.json"), nil
}

func (c Cache) Read() (Usage, time.Time, error) {
	raw, err := os.ReadFile(c.Path)
	if err != nil {
		return Usage{}, time.Time{}, ErrCacheMiss
	}
	var out cached
	if err := json.Unmarshal(raw, &out); err != nil {
		return Usage{}, time.Time{}, ErrCacheMiss
	}
	return out.Usage, out.FetchedAt, nil
}

func (c Cache) Write(u Usage) error {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		return fmt.Errorf("create cache dir: %w", err)
	}
	raw, err := json.Marshal(cached{FetchedAt: time.Now(), Usage: u})
	if err != nil {
		return fmt.Errorf("encode cache: %w", err)
	}
	tmp := c.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("write cache: %w", err)
	}
	return os.Rename(tmp, c.Path)
}

// FetchWithCache serves a fresh cache entry without touching the provider and
// falls back to a stale entry when the provider fails.
func FetchWithCache(ctx context.Context, p Provider, c Cache, ttl time.Duration, now func() time.Time) (Usage, error) {
	if now == nil {
		now = time.Now
	}
	if u, fetchedAt, err := c.Read(); err == nil && now().Sub(fetchedAt) < ttl {
		return u, nil
	}
	u, err := p.FetchUsage(ctx)
	if err == nil {
		_ = c.Write(u)
		return u, nil
	}
	if stale, _, readErr := c.Read(); readErr == nil {
		return stale, nil
	}
	return Usage{}, err
}
