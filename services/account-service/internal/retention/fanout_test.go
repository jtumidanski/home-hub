package retention

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus/hooks/test"
)

// runsServer serves runs the way a reaper service does: newest first, capped at
// the requested limit. It records each request's query.
func runsServer(t *testing.T, runs []internalRunResp) (*HTTPFanout, func() []url.Values) {
	t.Helper()
	var mu sync.Mutex
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.Query())
		mu.Unlock()
		out := slices.Clone(runs)
		slices.SortFunc(out, func(a, b internalRunResp) int {
			if a.StartedAt > b.StartedAt {
				return -1
			}
			return 1
		})
		if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n < len(out) {
			out = out[:n]
		}
		_ = json.NewEncoder(w).Encode(internalRunsList{Runs: out})
	}))
	t.Cleanup(srv.Close)
	l, _ := test.NewNullLogger()
	fan := NewHTTPFanout(map[string]string{"productivity-service": srv.URL}, "token", l)
	return fan, func() []url.Values {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(queries)
	}
}

func testRuns(n int, kind string, scopeID uuid.UUID, day int) []internalRunResp {
	out := make([]internalRunResp, n)
	for i := range out {
		out[i] = internalRunResp{
			Service:   "productivity-service",
			RunId:     uuid.New().String(),
			ScopeKind: kind,
			ScopeId:   scopeID.String(),
			StartedAt: fmt.Sprintf("2026-01-%02dT00:%02d:%02dZ", day, i/60, i%60),
		}
	}
	return out
}

func scopeIDs(runs []RunRest) []string {
	var out []string
	for _, r := range runs {
		out = append(out, r.Scope+":"+r.ScopeId)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestListRunsReturnsOnlyTheCallersScopes(t *testing.T) {
	h1, h2, a, b := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	runs := slices.Concat(
		testRuns(1, "household", h1, 1), testRuns(1, "household", h2, 2),
		testRuns(1, "user", a, 3), testRuns(1, "user", b, 4),
		// A matching id under the wrong kind is not a match.
		testRuns(1, "user", h1, 5), testRuns(1, "household", a, 6),
	)
	fan, _ := runsServer(t, runs)

	tests := []struct {
		name  string
		scope RunScope
		want  []string
	}{
		{"household and user", RunScope{HouseholdID: h1, UserID: a}, []string{"household:" + h1.String(), "user:" + a.String()}},
		{"no household", RunScope{UserID: a}, []string{"user:" + a.String()}},
		{"no user", RunScope{HouseholdID: h1}, []string{"household:" + h1.String()}},
		{"nothing", RunScope{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fan.ListRuns(context.Background(), uuid.New(), tt.scope, "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(tt.want)
			if !slices.Equal(scopeIDs(got), tt.want) {
				t.Errorf("scopes %v, want %v", scopeIDs(got), tt.want)
			}
		})
	}

	t.Run("nil scope ids match nothing", func(t *testing.T) {
		fan, _ := runsServer(t, slices.Concat(testRuns(1, "household", uuid.Nil, 1), testRuns(1, "user", uuid.Nil, 2)))
		got, err := fan.ListRuns(context.Background(), uuid.New(), RunScope{}, "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Errorf("got %d runs, want 0", len(got))
		}
	})
}

func TestListRunsFiltersBeforeLimiting(t *testing.T) {
	h1, h2 := uuid.New(), uuid.New()
	fan, _ := runsServer(t, slices.Concat(testRuns(30, "household", h2, 2), testRuns(5, "household", h1, 1)))

	got, err := fan.ListRuns(context.Background(), uuid.New(), RunScope{HouseholdID: h1}, "", "", "20")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d runs, want 5", len(got))
	}
}

func TestListRunsLimit(t *testing.T) {
	h1 := uuid.New()
	fan, queries := runsServer(t, testRuns(150, "household", h1, 1))
	// The server honours the per-service limit, so 150 matching runs would be
	// trimmed to it before reaching the fanout.
	for limit, want := range map[string]int{"": 20, "3": 3, "500": 100, "bad": 20, "-1": 20} {
		got, err := fan.ListRuns(context.Background(), uuid.New(), RunScope{HouseholdID: h1}, "", "", limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("limit %q: got %d runs, want %d", limit, len(got), want)
		}
	}
	for _, q := range queries() {
		if q.Get("limit") != "100" {
			t.Errorf("per-service limit %q, want 100", q.Get("limit"))
		}
	}
}

func TestListRunsEscapesQueryValues(t *testing.T) {
	fan, queries := runsServer(t, nil)
	tenantID := uuid.New()
	category, trigger := "x&tenant_id="+uuid.New().String(), "manual&limit=1"

	if _, err := fan.ListRuns(context.Background(), tenantID, RunScope{}, category, trigger, ""); err != nil {
		t.Fatal(err)
	}
	got := queries()
	if len(got) != 1 {
		t.Fatalf("got %d requests, want 1", len(got))
	}
	want := url.Values{"tenant_id": {tenantID.String()}, "limit": {"100"}, "category": {category}, "trigger": {trigger}}
	if got[0].Encode() != want.Encode() {
		t.Errorf("query %q, want %q", got[0].Encode(), want.Encode())
	}
}
