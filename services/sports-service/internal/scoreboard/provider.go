package scoreboard

import (
	"context"
	"errors"
)

var (
	ErrInvalidRequest = errors.New("invalid scoreboard request")
	ErrWeekNotFound   = errors.New("week not in provider calendar")
	ErrUpstream       = errors.New("upstream provider failure")
)

// Provider supplies fully normalized scoreboards, including calendar and navigation.
type Provider interface {
	Current(ctx context.Context) (Scoreboard, error)
	Week(ctx context.Context, ref WeekRef) (Scoreboard, error)
}
