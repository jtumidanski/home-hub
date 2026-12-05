package scoreboard

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock(t time.Time) *fakeClock { return &fakeClock{t: t} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fakeResp struct {
	sb  Scoreboard
	err error
}

// fakeProvider returns configured responses per key ("current" or WeekRef string),
// counts calls, and optionally blocks until release is closed.
type fakeProvider struct {
	mu      sync.Mutex
	resp    map[string]fakeResp
	calls   map[string]int
	started chan struct{} // receives one value per call when non-nil
	release chan struct{} // calls block until closed when non-nil
	ctxErrs []error
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{resp: map[string]fakeResp{}, calls: map[string]int{}}
}

func (f *fakeProvider) set(k string, sb Scoreboard, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resp[k] = fakeResp{sb, err}
}

func (f *fakeProvider) count(k string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[k]
}

func (f *fakeProvider) do(ctx context.Context, k string) (Scoreboard, error) {
	f.mu.Lock()
	f.calls[k]++
	r := f.resp[k]
	started, release := f.started, f.release
	f.mu.Unlock()
	if started != nil {
		started <- struct{}{}
	}
	if release != nil {
		<-release
	}
	f.mu.Lock()
	f.ctxErrs = append(f.ctxErrs, ctx.Err())
	f.mu.Unlock()
	return r.sb, r.err
}

func (f *fakeProvider) Current(ctx context.Context) (Scoreboard, error) {
	return f.do(ctx, "current")
}

func (f *fakeProvider) Week(ctx context.Context, ref WeekRef) (Scoreboard, error) {
	return f.do(ctx, ref.String())
}

func testLogger() logrus.FieldLogger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

func boardFor(t *testing.T, ref WeekRef, start, end time.Time) Scoreboard {
	t.Helper()
	sb, err := NewBuilder().SetWeek(CalendarWeek{Ref: ref, Start: start, End: end}).Build()
	if err != nil {
		t.Fatal(err)
	}
	return sb
}

func TestProcessorGet(t *testing.T) {
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	w13 := WeekRef{2026, 2, 13}
	w12 := WeekRef{2026, 2, 12}
	w29 := WeekRef{2026, 2, 29}

	setup := func(t *testing.T) (*fakeProvider, *fakeClock, *Service) {
		fp := newFakeProvider()
		fc := newFakeClock(t0)
		fp.set("current", boardFor(t, w13, t0.Add(-24*time.Hour), t0.Add(48*time.Hour)), nil)
		fp.set(w13.String(), boardFor(t, w13, t0.Add(-24*time.Hour), t0.Add(48*time.Hour)), nil)
		fp.set(w12.String(), boardFor(t, w12, t0.Add(-200*time.Hour), t0.Add(-24*time.Hour)), nil)
		fp.set(w29.String(), Scoreboard{}, ErrWeekNotFound)
		return fp, fc, NewService(fp, fc.Now)
	}
	proc := func(svc *Service) *Processor {
		return NewProcessor(testLogger(), context.Background(), svc)
	}

	t.Run("miss then hit", func(t *testing.T) {
		fp, _, svc := setup(t)
		p := proc(svc)
		if _, err := p.Get(Request{}); err != nil {
			t.Fatal(err)
		}
		r, err := p.Get(Request{})
		if err != nil {
			t.Fatal(err)
		}
		if fp.count("current") != 1 {
			t.Fatalf("calls = %d", fp.count("current"))
		}
		if r.Stale || !r.IsCurrent || !r.FetchedAt.Equal(t0) {
			t.Fatalf("result = %+v", r)
		}
	})

	t.Run("refetch after expiry", func(t *testing.T) {
		fp, fc, svc := setup(t)
		p := proc(svc)
		_, _ = p.Get(Request{})
		fc.Advance(UpcomingTTL + time.Second)
		if _, err := p.Get(Request{}); err != nil {
			t.Fatal(err)
		}
		if fp.count("current") != 2 {
			t.Fatalf("calls = %d", fp.count("current"))
		}
	})

	t.Run("singleflight", func(t *testing.T) {
		fp, _, svc := setup(t)
		fp.started = make(chan struct{}, 10)
		fp.release = make(chan struct{})
		const n = 10
		var wg sync.WaitGroup
		results := make([]Result, n)
		errs := make([]error, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], errs[i] = proc(svc).Get(Request{Ref: &w13})
			}(i)
		}
		<-fp.started // the single fetch is in flight
		// Callers arriving after the fetch completes hit the cache, so the
		// single-call assertion holds regardless of scheduling.
		close(fp.release)
		wg.Wait()
		if fp.count(w13.String()) != 1 {
			t.Fatalf("calls = %d", fp.count(w13.String()))
		}
		for i := 0; i < n; i++ {
			if errs[i] != nil || results[i].Scoreboard.Week().Ref != w13 {
				t.Fatalf("caller %d: %+v %v", i, results[i], errs[i])
			}
		}
	})

	t.Run("canceled caller does not cancel shared fetch", func(t *testing.T) {
		fp, _, svc := setup(t)
		fp.started = make(chan struct{}, 2)
		fp.release = make(chan struct{})
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[0] = NewProcessor(testLogger(), canceled, svc).Get(Request{Ref: &w13})
		}()
		<-fp.started
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[1] = proc(svc).Get(Request{Ref: &w13})
		}()
		close(fp.release)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("caller %d: %v", i, err)
			}
		}
		for _, e := range fp.ctxErrs {
			if e != nil {
				t.Fatalf("provider ctx err = %v", e)
			}
		}
	})

	t.Run("stale under 24h", func(t *testing.T) {
		fp, fc, svc := setup(t)
		p := proc(svc)
		_, _ = p.Get(Request{})
		fc.Advance(2 * time.Hour)
		fp.set("current", Scoreboard{}, ErrUpstream)
		r, err := p.Get(Request{})
		if err != nil {
			t.Fatal(err)
		}
		if !r.Stale || !r.FetchedAt.Equal(t0) {
			t.Fatalf("result = %+v", r)
		}
	})

	t.Run("stale over 24h", func(t *testing.T) {
		fp, fc, svc := setup(t)
		p := proc(svc)
		_, _ = p.Get(Request{})
		fc.Advance(25 * time.Hour)
		fp.set("current", Scoreboard{}, ErrUpstream)
		if _, err := p.Get(Request{}); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("no cache and upstream error", func(t *testing.T) {
		fp, _, svc := setup(t)
		fp.set("current", Scoreboard{}, ErrUpstream)
		if _, err := proc(svc).Get(Request{}); !errors.Is(err, ErrUpstream) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("unknown provider error is not rewrapped", func(t *testing.T) {
		fp, _, svc := setup(t)
		fp.set("current", Scoreboard{}, errors.New("boom"))
		_, err := proc(svc).Get(Request{})
		if err == nil || errors.Is(err, ErrUpstream) || errors.Is(err, ErrWeekNotFound) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("negative caching", func(t *testing.T) {
		fp, _, svc := setup(t)
		p := proc(svc)
		for i := 0; i < 2; i++ {
			if _, err := p.Get(Request{Ref: &w29}); !errors.Is(err, ErrWeekNotFound) {
				t.Fatalf("err = %v", err)
			}
		}
		if fp.count(w29.String()) != 1 {
			t.Fatalf("calls = %d", fp.count(w29.String()))
		}
	})

	t.Run("negative entry and upstream failure", func(t *testing.T) {
		fp, fc, svc := setup(t)
		p := proc(svc)
		_, _ = p.Get(Request{Ref: &w29})
		fc.Advance(7 * time.Hour)
		fp.set(w29.String(), Scoreboard{}, ErrUpstream)
		if _, err := p.Get(Request{Ref: &w29}); !errors.Is(err, ErrWeekNotFound) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("current write-through", func(t *testing.T) {
		fp, _, svc := setup(t)
		p := proc(svc)
		if _, err := p.Get(Request{}); err != nil {
			t.Fatal(err)
		}
		r, err := p.Get(Request{Ref: &w13})
		if err != nil {
			t.Fatal(err)
		}
		if fp.count(w13.String()) != 0 || !r.IsCurrent {
			t.Fatalf("week calls = %d, result = %+v", fp.count(w13.String()), r)
		}
	})

	t.Run("IsCurrent via peek", func(t *testing.T) {
		_, _, svc := setup(t)
		p := proc(svc)
		_, _ = p.Get(Request{})
		r, err := p.Get(Request{Ref: &w12})
		if err != nil {
			t.Fatal(err)
		}
		if r.IsCurrent {
			t.Fatal("week 12 must not be current")
		}
	})

	t.Run("IsCurrent via date fallback", func(t *testing.T) {
		_, _, svc := setup(t)
		r, err := proc(svc).Get(Request{Ref: &w13})
		if err != nil || !r.IsCurrent {
			t.Fatalf("within window: %+v %v", r, err)
		}

		_, fc2, svc2 := setup(t)
		fc2.Advance(72 * time.Hour) // now >= End
		r, err = proc(svc2).Get(Request{Ref: &w13})
		if err != nil || r.IsCurrent {
			t.Fatalf("past end: %+v %v", r, err)
		}
	})
}
