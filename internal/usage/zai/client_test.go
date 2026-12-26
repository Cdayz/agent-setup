package zai_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/usage"
	"github.com/cdayz/agents-setup/internal/usage/zai"
)

func loadFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "quota_response.json"))
	require.NoError(t, err)
	return raw
}

func TestFetchUsageSendsRawTokenAndParsesWindows(t *testing.T) {
	fixture := loadFixture(t)

	var gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok-123", 5*time.Second)
	got, err := client.FetchUsage(context.Background())
	require.NoError(t, err)

	require.Equal(t, "/api/monitor/usage/quota/limit", gotPath)
	require.Equal(t, "tok-123", gotAuth, "token must be sent raw, no Bearer prefix")
	require.Len(t, got.Windows, 2)

	fiveHour := got.Windows[0]
	require.Equal(t, "5h", fiveHour.Label)
	require.InDelta(t, 41.6, fiveHour.UsedPercent, 1e-9)
	require.Equal(t, time.UnixMilli(1798500000000), fiveHour.ResetsAt)

	weekly := got.Windows[1]
	require.Equal(t, "week", weekly.Label)
	require.InDelta(t, 12.5, weekly.UsedPercent, 1e-9)
	require.Equal(t, time.UnixMilli(1798700000000), weekly.ResetsAt)
}

func TestFetchUsageParsesCreditLimitShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":200,"msg":"Operation successful","data":{"limits":[
			{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":28000,"currentValue":443,"remaining":27556,"percentage":1,"nextResetTime":1798289539588},
			{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":140000,"currentValue":25667,"remaining":114332,"percentage":8,"nextResetTime":1798700000000}
		]}}`))
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok", time.Second)
	got, err := client.FetchUsage(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Windows, 2)
	require.Equal(t, "5h", got.Windows[0].Label)
	require.InDelta(t, 1, got.Windows[0].UsedPercent, 1e-9)
	require.Equal(t, time.UnixMilli(1798289539588), got.Windows[0].ResetsAt)
	require.Equal(t, "week", got.Windows[1].Label)
	require.InDelta(t, 8, got.Windows[1].UsedPercent, 1e-9)
}

func TestWindowPercentageComputedFromCreditsWhenMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"limits":[
			{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":28000,"currentValue":7000,"nextResetTime":1798289539588},
			{"type":"CREDIT_LIMIT","unit":6,"number":1,"percentage":4,"nextResetTime":1798700000000}
		]}}`))
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok", time.Second)
	got, err := client.FetchUsage(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Windows, 2)
	require.InDelta(t, 25, got.Windows[0].UsedPercent, 1e-9, "percent computed from currentValue/usage")
	require.InDelta(t, 4, got.Windows[1].UsedPercent, 1e-9)
}

func TestFetchUsageFallsBackToResetOrderWithoutUnitInfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"limits":[
			{"type":"TOKENS_LIMIT","percentage":70,"nextResetTime":3000},
			{"type":"TOKENS_LIMIT","percentage":20,"nextResetTime":9000}
		]}}`))
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok", time.Second)
	got, err := client.FetchUsage(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Windows, 2)
	require.InDelta(t, 70, got.Windows[0].UsedPercent, 1e-9)
	require.InDelta(t, 20, got.Windows[1].UsedPercent, 1e-9)
}

func TestFetchUsageWithoutTokenFailsClosed(t *testing.T) {
	client := zai.NewClient("https://api.z.ai", "", time.Second)
	_, err := client.FetchUsage(context.Background())
	require.ErrorIs(t, err, usage.ErrNoToken)
}

func TestFetchUsageReportsNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("Forbidden"))
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok", time.Second)
	_, err := client.FetchUsage(context.Background())
	require.ErrorContains(t, err, "403")
}

func TestFetchUsageWithoutWindowsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"limits":[]}}`))
	}))
	defer srv.Close()

	client := zai.NewClient(srv.URL, "tok", time.Second)
	_, err := client.FetchUsage(context.Background())
	require.ErrorIs(t, err, usage.ErrNoData)
	require.ErrorContains(t, err, "body", "the response body must be included for diagnosis")
}
