package scoreboard

import (
	"context"
	"errors"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/sync/singleflight"
)

const fetchTimeout = 5 * time.Second

// Service is the long-lived, process-wide scoreboard state: provider, cache,
// in-flight fetch coalescing and clock.
type Service struct {
	provider Provider
	cache    *cache
	group    singleflight.Group
	now      func() time.Time
}

func NewService(p Provider, now func() time.Time) *Service {
	return &Service{provider: p, cache: newCache(CacheCapacity), now: now}
}

func (s *Service) Now() time.Time { return s.now() }

// Request selects a week; a nil Ref means the current week.
type Request struct {
	Ref *WeekRef
}

type Result struct {
	Scoreboard Scoreboard
	FetchedAt  time.Time
	Stale      bool
	IsCurrent  bool
}

// Processor is the per-request wrapper around Service.
type Processor struct {
	l   logrus.FieldLogger
	ctx context.Context
	svc *Service
}

func NewProcessor(l logrus.FieldLogger, ctx context.Context, svc *Service) *Processor {
	return &Processor{l: l, ctx: ctx, svc: svc}
}

func (p *Processor) Get(req Request) (Result, error) {
	k := currentKey()
	if req.Ref != nil {
		k = weekKey(*req.Ref)
	}
	now := p.svc.now()

	if e, fresh, ok := p.svc.cache.get(k, now); ok && fresh {
		p.l.WithField("key", k.String()).WithField("cache", "hit").Debug("Scoreboard served from cache.")
		if e.notFound {
			return Result{}, ErrWeekNotFound
		}
		return p.result(k, e, false, now), nil
	}

	// Captured before the fetch so a failed refresh can fall back to it.
	prior, hadPrior := p.svc.cache.peek(k)

	start := time.Now()
	v, err, shared := p.svc.group.Do(k.String(), func() (interface{}, error) {
		return p.fetch(k)
	})
	l := p.l.WithFields(logrus.Fields{
		"key":         k.String(),
		"duration_ms": time.Since(start).Milliseconds(),
		"cache":       "miss",
		"shared":      shared,
	})

	switch {
	case err == nil:
		l.WithField("status", "ok").Info("Scoreboard fetched.")
		return p.result(k, v.(entry), false, p.svc.now()), nil
	case errors.Is(err, ErrWeekNotFound):
		l.WithField("status", "not_found").Info("Scoreboard week not found.")
		return Result{}, err
	}

	l.WithField("status", "error").WithError(err).Info("Scoreboard fetch failed.")
	if hadPrior && errors.Is(err, ErrUpstream) {
		if prior.notFound {
			return Result{}, ErrWeekNotFound
		}
		if now := p.svc.now(); now.Sub(prior.fetchedAt) < StaleLimit {
			p.l.WithField("key", k.String()).WithField("cache", "stale").Warn("Serving stale scoreboard.")
			return p.result(k, prior, true, now), nil
		}
	}
	return Result{}, err
}

// fetch runs under singleflight with a context detached from any one caller.
func (p *Processor) fetch(k cacheKey) (entry, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(p.ctx), fetchTimeout)
	defer cancel()

	// Re-check under singleflight: another fetch may have populated the cache
	// between the caller's miss and entering the group.
	if e, fresh, ok := p.svc.cache.get(k, p.svc.now()); ok && fresh {
		if e.notFound {
			return entry{}, ErrWeekNotFound
		}
		return e, nil
	}

	var (
		sb  Scoreboard
		err error
	)
	if k.current {
		sb, err = p.svc.provider.Current(ctx)
	} else {
		sb, err = p.svc.provider.Week(ctx, k.ref)
	}
	now := p.svc.now()
	if err != nil {
		if errors.Is(err, ErrWeekNotFound) {
			p.svc.cache.put(k, entry{notFound: true, fetchedAt: now, expiresAt: now.Add(NotFoundTTL)})
			return entry{}, err
		}
		return entry{}, err
	}

	e := entry{sb: sb, fetchedAt: now, expiresAt: now.Add(ttlFor(sb, k.current, now))}
	p.svc.cache.put(k, e)
	if k.current {
		p.svc.cache.put(weekKey(sb.Week().Ref), entry{sb: sb, fetchedAt: now, expiresAt: now.Add(ttlFor(sb, false, now))})
	}
	return e, nil
}

func (p *Processor) result(k cacheKey, e entry, stale bool, now time.Time) Result {
	return Result{Scoreboard: e.sb, FetchedAt: e.fetchedAt, Stale: stale, IsCurrent: p.isCurrent(k, e.sb, now)}
}

func (p *Processor) isCurrent(k cacheKey, sb Scoreboard, now time.Time) bool {
	if k.current {
		return true
	}
	if ce, ok := p.svc.cache.peek(currentKey()); ok && !ce.notFound {
		return ce.sb.Week().Ref == k.ref
	}
	w := sb.Week()
	return !now.Before(w.Start) && now.Before(w.End)
}
