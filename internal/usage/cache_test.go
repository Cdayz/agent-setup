package usage_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/usage"
)

type stubProvider struct {
	usage usage.Usage
	err   error
	calls int
}

func (s *stubProvider) FetchUsage(context.Context) (usage.Usage, error) {
	s.calls++
	return s.usage, s.err
}

func sampleUsage() usage.Usage {
	base := time.UnixMilli(1798500000000).UTC()
	return usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: base},
		{Label: "week", UsedPercent: 12.5, ResetsAt: base.Add(48 * time.Hour)},
	}}
}

func TestCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "usage.json")
	cache := usage.Cache{Path: path}

	_, _, err := cache.Read()
	require.ErrorIs(t, err, usage.ErrCacheMiss)

	want := sampleUsage()
	require.NoError(t, cache.Write(want))

	got, fetchedAt, err := cache.Read()
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.WithinDuration(t, time.Now(), fetchedAt, time.Minute)
}

func TestFetchWithCacheServesFreshEntryWithoutProviderCall(t *testing.T) {
	cache := usage.Cache{Path: filepath.Join(t.TempDir(), "usage.json")}
	require.NoError(t, cache.Write(sampleUsage()))

	provider := &stubProvider{}
	now := time.Now()
	got, err := usage.FetchWithCache(context.Background(), provider, cache, time.Minute, func() time.Time { return now })
	require.NoError(t, err)
	require.Len(t, got.Windows, 2)
	require.Zero(t, provider.calls)
}

func TestFetchWithCacheRefetchesWhenStale(t *testing.T) {
	cache := usage.Cache{Path: filepath.Join(t.TempDir(), "usage.json")}
	require.NoError(t, cache.Write(sampleUsage()))

	provider := &stubProvider{usage: sampleUsage()}
	start := time.Now()
	current := start
	clock := func() time.Time { return current }

	current = start.Add(2 * time.Minute)
	_, err := usage.FetchWithCache(context.Background(), provider, cache, time.Minute, clock)
	require.NoError(t, err)
	require.Equal(t, 1, provider.calls)
}

func TestFetchWithCacheFallsBackToStaleOnProviderError(t *testing.T) {
	cache := usage.Cache{Path: filepath.Join(t.TempDir(), "usage.json")}
	require.NoError(t, cache.Write(sampleUsage()))

	provider := &stubProvider{err: errors.New("network down")}
	_, err := usage.FetchWithCache(context.Background(), provider, cache, time.Minute, time.Now)
	require.NoError(t, err, "stale entry must mask provider failure")

	empty := &usage.Cache{Path: filepath.Join(t.TempDir(), "missing.json")}
	_, err = usage.FetchWithCache(context.Background(), provider, *empty, time.Minute, time.Now)
	require.Error(t, err)
}
