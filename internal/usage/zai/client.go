// Package zai implements usage.Provider for the z.ai GLM coding plan.
package zai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/usage"
)

const quotaLimitPath = "/api/monitor/usage/quota/limit"

// z.ai encodes the window size as unit/number: unit 3 (hours) with number 5 is
// the 5-hour window, unit 6 (days) with number 1 the weekly one.
const (
	unitHour = 3
	unitDay  = 6

	fiveHourLabel = "5h"
	weeklyLabel   = "week"
)

type limit struct {
	Kind         string  `json:"type"`
	Percentage   float64 `json:"percentage"`
	NextResetMs  int64   `json:"nextResetTime"`
	Unit         int     `json:"unit"`
	Number       int     `json:"number"`
	Usage        float64 `json:"usage"`
	CurrentValue float64 `json:"currentValue"`
}

type response struct {
	Data struct {
		Limits []limit `json:"limits"`
	} `json:"data"`
}

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewClient(baseURL, token string, timeout time.Duration) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: timeout},
	}
}

func (c *Client) FetchUsage(ctx context.Context) (usage.Usage, error) {
	if c.Token == "" {
		return usage.Usage{}, usage.ErrNoToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+quotaLimitPath, nil)
	if err != nil {
		return usage.Usage{}, fmt.Errorf("build request: %w", err)
	}
	// z.ai expects the raw token in Authorization, without a Bearer prefix.
	req.Header.Set("Authorization", c.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "en-US,en")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return usage.Usage{}, fmt.Errorf("fetch usage: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return usage.Usage{}, fmt.Errorf("read usage response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		snippet := body
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return usage.Usage{}, fmt.Errorf("fetch usage: status %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	var parsed response
	if err := json.Unmarshal(body, &parsed); err != nil {
		return usage.Usage{}, fmt.Errorf("parse usage response: %w: body: %.300s", err, bodySnippet(body))
	}
	windows, err := toUsage(parsed.Data.Limits)
	if err != nil {
		return usage.Usage{}, fmt.Errorf("%w: body: %.300s", err, bodySnippet(body))
	}
	return windows, nil
}

func bodySnippet(body []byte) string {
	return strings.TrimSpace(string(body))
}

func toUsage(limits []limit) (usage.Usage, error) {
	var tokens []limit
	for _, l := range limits {
		// Older z.ai responses used TOKENS_LIMIT; the current one uses
		// CREDIT_LIMIT with the same unit/number window encoding.
		if l.Kind != "TOKENS_LIMIT" && l.Kind != "CREDIT_LIMIT" {
			continue
		}
		tokens = append(tokens, l)
	}

	var fiveHour, weekly *limit
	for i := range tokens {
		switch {
		case tokens[i].Unit == unitHour && tokens[i].Number == 5:
			fiveHour = &tokens[i]
		case tokens[i].Unit == unitDay && tokens[i].Number == 1:
			weekly = &tokens[i]
		}
	}
	if fiveHour == nil && weekly == nil && len(tokens) > 0 {
		slices.SortFunc(tokens, func(a, b limit) int { return int(a.NextResetMs - b.NextResetMs) })
		fiveHour = &tokens[0]
		weekly = &tokens[len(tokens)-1]
	}
	if fiveHour == nil && weekly == nil {
		return usage.Usage{}, usage.ErrNoData
	}

	var windows []usage.Window
	if fiveHour != nil {
		windows = append(windows, toWindow(fiveHourLabel, *fiveHour))
	}
	if weekly != nil && weekly != fiveHour {
		windows = append(windows, toWindow(weeklyLabel, *weekly))
	}
	return usage.Usage{Windows: windows}, nil
}

func toWindow(label string, l limit) usage.Window {
	percent := l.Percentage
	if percent == 0 && l.Usage > 0 {
		percent = l.CurrentValue / l.Usage * 100
	}
	return usage.Window{
		Label:       label,
		UsedPercent: percent,
		ResetsAt:    time.UnixMilli(l.NextResetMs),
	}
}
