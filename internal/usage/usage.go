package usage

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNoToken = errors.New("usage: no auth token")
	ErrNoData  = errors.New("usage: response carries no usage windows")
)

// Window is one usage-limit window as reported by a subscription provider.
type Window struct {
	Label       string    `json:"label"`
	UsedPercent float64   `json:"used_percent"`
	ResetsAt    time.Time `json:"resets_at"`
}

type Usage struct {
	Windows []Window `json:"windows"`
}

// Provider fetches current usage windows for the active subscription.
type Provider interface {
	FetchUsage(ctx context.Context) (Usage, error)
}
