package espn

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
)

func serveFile(t *testing.T, name string, check func(*http.Request)) *httptest.Server {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			check(r)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClientRequests(t *testing.T) {
	l, _ := logtest.NewNullLogger()
	var gotUA string
	var gotQuery url.Values
	check := func(r *http.Request) { gotUA, gotQuery = r.Header.Get("User-Agent"), r.URL.Query() }

	t.Run("week sends exact query", func(t *testing.T) {
		srv := serveFile(t, "week-final.json", check)
		sb, err := NewClient(srv.URL, nil, l).Week(t.Context(), scoreboard.WeekRef{Season: 2026, SeasonType: 2, Week: 12})
		if err != nil {
			t.Fatal(err)
		}
		if len(sb.Games()) != 4 {
			t.Errorf("games = %d", len(sb.Games()))
		}
		want := url.Values{"seasontype": {"2"}, "week": {"12"}, "dates": {"2026"}}
		if !reflect.DeepEqual(gotQuery, want) {
			t.Errorf("query = %v, want %v", gotQuery, want)
		}
		if gotUA != "home-hub/1.0" {
			t.Errorf("user agent = %q", gotUA)
		}
	})

	t.Run("current sends no query", func(t *testing.T) {
		srv := serveFile(t, "current.json", check)
		if _, err := NewClient(srv.URL, nil, l).Current(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(gotQuery) != 0 {
			t.Errorf("query = %v", gotQuery)
		}
		if gotUA != "home-hub/1.0" {
			t.Errorf("user agent = %q", gotUA)
		}
	})
}

func TestClientErrors(t *testing.T) {
	l, _ := logtest.NewNullLogger()
	ref := scoreboard.WeekRef{Season: 2026, SeasonType: 2, Week: 12}

	tests := []struct {
		name    string
		handler http.HandlerFunc
		timeout time.Duration
	}{
		{"500", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }, 0},
		{"bad json", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("{nope")) }, 0},
		{"timeout", func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }, 50 * time.Millisecond},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			hc := &http.Client{}
			if tc.timeout > 0 {
				hc.Timeout = tc.timeout
			}
			c := NewClient(srv.URL, hc, l)
			if _, err := c.Current(t.Context()); !errors.Is(err, scoreboard.ErrUpstream) {
				t.Errorf("Current err = %v", err)
			}
			if _, err := c.Week(t.Context(), ref); !errors.Is(err, scoreboard.ErrUpstream) {
				t.Errorf("Week err = %v", err)
			}
		})
	}
}

func TestClientWeekNotFound(t *testing.T) {
	l, _ := logtest.NewNullLogger()
	tests := []struct {
		name     string
		echoWeek int // week number the served response claims; 0 keeps the fixture's own
		ref      scoreboard.WeekRef
	}{
		{"echo differs from request", 0, scoreboard.WeekRef{Season: 2026, SeasonType: 2, Week: 12}},
		{"echoed week missing from calendar", 25, scoreboard.WeekRef{Season: 2026, SeasonType: 2, Week: 25}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/current.json")
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if tc.echoWeek != 0 {
				doc["week"].(map[string]any)["number"] = tc.echoWeek
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(doc)
			}))
			defer srv.Close()
			if _, err := NewClient(srv.URL, nil, l).Week(t.Context(), tc.ref); !errors.Is(err, scoreboard.ErrWeekNotFound) {
				t.Errorf("err = %v, want ErrWeekNotFound", err)
			}
		})
	}
}
