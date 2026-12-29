package tools

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/services/mcp-service/internal/authn"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/downstream"
	"github.com/jtumidanski/home-hub/services/mcp-service/internal/ratelimit"
	"github.com/jtumidanski/home-hub/shared/go/logging"
)

type fakeInput struct {
	Value string `json:"value,omitempty"`
}

type countingLimiter struct {
	ratelimit.Limiter
	calls int
}

func (l *countingLimiter) Allow(key uuid.UUID, now time.Time) (bool, time.Duration) {
	l.calls++
	return l.Limiter.Allow(key, now)
}

const targetID = "0b0e7f3e-8d0a-4f4e-9a1c-2f6a1f0d9b11"

type fixture struct {
	t          *testing.T
	session    *mcp.ClientSession
	principal  *authn.Principal // nil sends no principal
	clock      time.Time
	limiter    *countingLimiter
	hook       *logtest.Hook
	handled    int
	downstream int
	// behavior is what the fake tool does after its downstream call.
	behavior func() (any, error)
	// targets is what the fake tool's targets function returns or does.
	targets func(in fakeInput, out any) Targets
	value   string // the argument of the next call
}

// newFixture serves a fake write tool on the full server, whatever the
// principal's access level.
func newFixture(t *testing.T, accessLevel string) *fixture {
	t.Helper()
	log, hook := logtest.NewNullLogger()
	f := &fixture{
		t:     t,
		clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		principal: &authn.Principal{
			Token: "jwt", KeyID: uuid.New(), UserID: uuid.New(),
			TenantID: uuid.New(), HouseholdID: uuid.New(), AccessLevel: accessLevel,
		},
		limiter:  &countingLimiter{Limiter: ratelimit.NewSlidingWindow(120, time.Minute)},
		hook:     hook,
		behavior: func() (any, error) { return map[string]any{"done": true}, nil },
		value:    "ARGUMENT-MARKER",
		targets: func(_ fakeInput, out any) Targets {
			ids := Targets{"id": targetID}
			if out != nil {
				ids["result_id"] = targetID
			}
			return ids
		},
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.downstream++
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(backend.Close)

	fake := define(
		Def{Name: "fake_write", Description: "fake", Write: true},
		func(ctx context.Context, d Deps, _ fakeInput) (any, error) {
			f.handled++
			if _, err := d.API.Do(ctx, downstream.Request{Method: http.MethodPost, URL: backend.URL, NoBody: true}); err != nil {
				return nil, err
			}
			return f.behavior()
		},
		func(in fakeInput, out any) Targets { return f.targets(in, out) },
	)
	_, full := newServers(Deps{
		API:     downstream.New(nil),
		Limiter: f.limiter,
		Log:     log,
		Now:     func() time.Time { return f.clock },
	}, "test", []Def{fake})

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return full },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := logging.WithField(r.Context(), "request_id", "req-1")
		if f.principal != nil {
			ctx = authn.WithPrincipal(ctx, *f.principal)
		}
		handler.ServeHTTP(w, r.WithContext(ctx))
	}))
	t.Cleanup(srv.Close)

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(),
		&mcp.StreamableClientTransport{Endpoint: srv.URL, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	f.session = session
	return f
}

func (f *fixture) call() (string, bool) {
	f.t.Helper()
	res, err := f.session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "fake_write", Arguments: map[string]any{"value": f.value},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

// onlyEntry returns the single log entry, after checking that no entry holds
// an argument.
func (f *fixture) onlyEntry() *logrus.Entry {
	f.t.Helper()
	entries := f.hook.AllEntries()
	if len(entries) != 1 {
		f.t.Fatalf("log entries = %d, want 1", len(entries))
	}
	line, err := entries[0].String()
	if err != nil {
		f.t.Fatal(err)
	}
	if strings.Contains(line, "MARKER") {
		f.t.Fatalf("log holds content: %s", line)
	}
	return entries[0]
}

func (f *fixture) wantRefusal(reason string) {
	f.t.Helper()
	e := f.onlyEntry()
	want := logrus.Fields{"reason": reason, "tool": "fake_write", "request_id": "req-1", "key_id": ""}
	if f.principal != nil {
		want["key_id"] = f.principal.KeyID.String()
	}
	if e.Level != logrus.WarnLevel || len(e.Data) != len(want) {
		f.t.Fatalf("entry = %s %v", e.Level, e.Data)
	}
	for k, v := range want {
		if e.Data[k] != v {
			f.t.Errorf("%s = %v, want %v", k, e.Data[k], v)
		}
	}
}

func TestAccessRefusal(t *testing.T) {
	for name, principal := range map[string]bool{"read key": true, "no principal": false} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "read")
			if !principal {
				f.principal = nil
			}

			text, isError := f.call()

			if !isError || !strings.Contains(text, "read-only") {
				t.Fatalf("got %v %q", isError, text)
			}
			if f.limiter.calls != 0 || f.handled != 0 || f.downstream != 0 {
				t.Fatalf("limiter %d, handler %d, downstream %d", f.limiter.calls, f.handled, f.downstream)
			}
			f.wantRefusal("access_denied")
		})
	}
}

func TestRateLimit(t *testing.T) {
	f := newFixture(t, "read_write")
	for i := 0; i < 120; i++ {
		if text, isError := f.call(); isError {
			t.Fatalf("call %d: %s", i, text)
		}
	}
	f.hook.Reset()
	f.clock = f.clock.Add(10 * time.Second)

	text, isError := f.call()

	if !isError || !strings.Contains(text, "Retry in 50 seconds") {
		t.Fatalf("got %v %q", isError, text)
	}
	if f.handled != 120 || f.downstream != 120 {
		t.Fatalf("handler %d, downstream %d, want 120", f.handled, f.downstream)
	}
	f.wantRefusal("rate_limited")

	f.clock = f.clock.Add(49*time.Second + 500*time.Millisecond)
	if text, _ := f.call(); !strings.Contains(text, "Retry in 1 seconds") {
		t.Fatalf("got %q, want the wait rounded up", text)
	}
}

func TestWriteLog(t *testing.T) {
	for name, tc := range map[string]struct {
		behavior func() (any, error)
		outcome  string
		text     string
		result   bool
	}{
		"ok": {
			func() (any, error) { return map[string]any{"name": "RESULT-MARKER"}, nil },
			"ok", `{"name":"RESULT-MARKER"}`, true,
		},
		"downstream error": {
			func() (any, error) { return nil, &downstream.Error{Status: 409, Message: "MESSAGE-MARKER"} },
			"error", "409: MESSAGE-MARKER", false,
		},
		"validation error": {
			func() (any, error) { _, err := parseID("value", "nope"); return nil, err },
			"error", "value must be a valid ID", false,
		},
		"other error": {
			func() (any, error) { return nil, io.ErrClosedPipe },
			"error", "The service is unavailable. Request ID: req-1", false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "read_write")
			behavior := tc.behavior
			f.behavior = func() (any, error) {
				f.clock = f.clock.Add(1500 * time.Millisecond)
				return behavior()
			}

			text, isError := f.call()

			if text != tc.text || isError != (tc.outcome == "error") {
				t.Fatalf("got %v %q, want %q", isError, text, tc.text)
			}
			e := f.onlyEntry()
			if e.Message != "mcp_write" || e.Level != logrus.InfoLevel || len(e.Data) != 9 {
				t.Fatalf("entry = %s %q %v", e.Level, e.Message, e.Data)
			}
			p := f.principal
			for k, v := range map[string]any{
				"request_id": "req-1", "key_id": p.KeyID.String(), "user_id": p.UserID.String(),
				"tenant_id": p.TenantID.String(), "household_id": p.HouseholdID.String(),
				"tool": "fake_write", "outcome": tc.outcome, "duration_ms": int64(1500),
			} {
				if e.Data[k] != v {
					t.Errorf("%s = %v, want %v", k, e.Data[k], v)
				}
			}
			targets, ok := e.Data["targets"].(Targets)
			if !ok || targets["id"] != targetID || (targets["result_id"] != nil) != tc.result {
				t.Errorf("targets = %v", e.Data["targets"])
			}
		})
	}
}

func TestDownstreamFailureWarning(t *testing.T) {
	for _, status := range []int{0, 500} {
		f := newFixture(t, "read_write")
		f.behavior = func() (any, error) { return nil, &downstream.Error{Status: status, Message: "MESSAGE-MARKER"} }

		f.call()

		entries := f.hook.AllEntries()
		if len(entries) != 2 || entries[0].Message != "downstream request failed" || entries[1].Message != "mcp_write" {
			t.Fatalf("status %d: entries = %v", status, entries)
		}
		want := logrus.Fields{"request_id": "req-1", "key_id": f.principal.KeyID.String(), "tool": "fake_write", "status": status}
		if entries[0].Level != logrus.WarnLevel || !reflect.DeepEqual(entries[0].Data, want) {
			t.Errorf("status %d: %s %v", status, entries[0].Level, entries[0].Data)
		}
	}
}

func TestTargetsHoldOnlyIDs(t *testing.T) {
	f := newFixture(t, "read_write")
	f.value = "ID-MARKER"
	f.targets = func(in fakeInput, _ any) Targets {
		return Targets{
			"id": in.Value, "good": targetID, "upper": strings.ToUpper(targetID), "urn": "urn:uuid:" + targetID,
			"list": []string{targetID, in.Value}, "none": []string{in.Value}, "number": 7,
			"nested": map[string]any{"v": in.Value}, "any": []any{targetID},
		}
	}

	f.call()

	want := Targets{"good": targetID, "list": []string{targetID}}
	if got := f.onlyEntry().Data["targets"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("targets = %#v", got)
	}
}

func TestPanickingTargetsKeepsTheResult(t *testing.T) {
	for name, fails := range map[string]bool{"success": false, "failure": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "read_write")
			if fails {
				f.behavior = func() (any, error) { return nil, &downstream.Error{Status: 409, Message: "taken"} }
			}
			f.targets = func(fakeInput, any) Targets { panic("PANIC-MARKER") }

			text, isError := f.call()

			want := `{"done":true}`
			if fails {
				want = "409: taken"
			}
			if text != want || isError != fails {
				t.Fatalf("got %v %q", isError, text)
			}
			var written bool
			for _, e := range f.hook.AllEntries() {
				line, err := e.String()
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(line, "MARKER") {
					t.Fatalf("log holds content: %s", line)
				}
				written = written || e.Message == "mcp_write"
			}
			if !written {
				t.Fatal("no write entry")
			}
		})
	}
}

func TestPanicBecomesGenericError(t *testing.T) {
	f := newFixture(t, "read_write")
	f.behavior = func() (any, error) { panic("PANIC-MARKER") }

	text, isError := f.call()

	if !isError || text != "The service is unavailable. Request ID: req-1" {
		t.Fatalf("got %v %q", isError, text)
	}
	var panicked bool
	for _, e := range f.hook.AllEntries() {
		line, err := e.String()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, "MARKER") {
			t.Fatalf("log holds content: %s", line)
		}
		if e.Data["panic_type"] == "string" && e.Data["tool"] == "fake_write" {
			panicked = true
		}
		if e.Message == "mcp_write" && e.Data["outcome"] != "error" {
			t.Errorf("outcome = %v", e.Data["outcome"])
		}
	}
	if !panicked {
		t.Fatal("no panic entry")
	}
}

// A call whose context is done sends nothing. API is nil, so a request would
// panic.
func TestAddShoppingItemsStopsWhenContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	out, err := addShoppingItems(ctx, Deps{}, addShoppingItemsInput{
		ListID: targetID, Items: []newShoppingItem{{Name: "Milk"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	result := out.(partialResult).output.(addItemsOutput)
	if result.Attempted != 0 || result.Results[0].Status != statusNotAttempted {
		t.Errorf("result = %+v", result)
	}
}
