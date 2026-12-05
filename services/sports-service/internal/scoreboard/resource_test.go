package scoreboard

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"

	"github.com/jtumidanski/home-hub/shared/go/server"
)

func TestScoreboardHandler(t *testing.T) {
	t0 := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	start, end := t0.Add(-24*time.Hour), t0.Add(48*time.Hour)

	away, _ := NewTeamLineBuilder().SetAbbreviation("KC").Build()
	home, _ := NewTeamLineBuilder().SetAbbreviation("LAR").Build()
	g, err := NewGameBuilder().SetId("1").SetKickoff(t0).SetState(StateScheduled).SetAway(away).SetHome(home).Build()
	if err != nil {
		t.Fatal(err)
	}
	board := func(ref WeekRef) Scoreboard {
		sb, err := NewBuilder().SetWeek(CalendarWeek{Ref: ref, Start: start, End: end}).SetGames([]Game{g}).Build()
		if err != nil {
			t.Fatal(err)
		}
		return sb
	}

	newRouter := func(fp *fakeProvider) *mux.Router {
		svc := NewService(fp, newFakeClock(t0).Now)
		router := mux.NewRouter()
		InitializeRoutes(svc)(testLogger(), server.GetServerInformation(), router)
		return router
	}
	okProvider := func() *fakeProvider {
		fp := newFakeProvider()
		fp.set("current", board(WeekRef{2026, 2, 13}), nil)
		fp.set("2026-2-12", board(WeekRef{2026, 2, 12}), nil)
		fp.set("2027-2-1", board(WeekRef{2027, 2, 1}), nil)
		fp.set("2026-2-30", Scoreboard{}, ErrWeekNotFound)
		return fp
	}
	get := func(router *mux.Router, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	t.Run("success", func(t *testing.T) {
		router := newRouter(okProvider())
		rec := get(router, "/sports/nfl/scoreboard")
		if rec.Code != 200 {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		var body struct {
			Data struct {
				Type       string                     `json:"type"`
				Id         string                     `json:"id"`
				Attributes map[string]json.RawMessage `json:"attributes"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Data.Type != "nfl-scoreboards" || body.Data.Id != "2026-2-13" {
			t.Fatalf("data = %+v", body.Data)
		}
		var games []map[string]json.RawMessage
		if err := json.Unmarshal(body.Data.Attributes["games"], &games); err != nil || len(games) != 1 {
			t.Fatalf("games: %v %v", err, games)
		}
		if p, ok := games[0]["period"]; !ok || string(p) != "null" {
			t.Fatalf("period = %q ok=%v", p, ok)
		}
	})

	t.Run("explicit week", func(t *testing.T) {
		rec := get(newRouter(okProvider()), "/sports/nfl/scoreboard?season=2026&seasonType=2&week=12")
		if rec.Code != 200 {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		var body struct{ Data struct{ Id string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body.Data.Id != "2026-2-12" {
			t.Fatalf("id = %s", body.Data.Id)
		}
	})

	statusCases := []struct {
		name  string
		query string
		want  int
	}{
		{"partial params", "season=2026&week=12", 400},
		{"non-integer", "season=x&seasonType=2&week=1", 400},
		{"seasonType 0", "season=2026&seasonType=0&week=1", 400},
		{"seasonType 4", "season=2026&seasonType=4&week=1", 400},
		{"week 0", "season=2026&seasonType=2&week=0", 400},
		{"week 31", "season=2026&seasonType=2&week=31", 400},
		{"season 1999", "season=1999&seasonType=2&week=1", 400},
		{"season 2028", "season=2028&seasonType=2&week=1", 400},
		{"season 2027 boundary", "season=2027&seasonType=2&week=1", 200},
		{"week 30 boundary not found", "season=2026&seasonType=2&week=30", 404},
	}
	for _, tc := range statusCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := get(newRouter(okProvider()), "/sports/nfl/scoreboard?"+tc.query)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
			if tc.want >= 400 {
				var body struct {
					Errors []map[string]any `json:"errors"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Errors) == 0 {
					t.Fatalf("not a JSON:API error: %v %s", err, rec.Body)
				}
				if _, ok := body.Errors[0]["status"]; !ok {
					t.Fatalf("errors[0].status missing: %s", rec.Body)
				}
			}
		})
	}

	errCases := []struct {
		name  string
		err   error
		want  int
		title string
	}{
		{"not found", ErrWeekNotFound, 404, "Week Not Found"},
		{"upstream", ErrUpstream, 502, "Scores Unavailable"},
		{"unknown", errors.New("boom"), 500, "Internal Server Error"},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			fp := newFakeProvider()
			fp.set("current", Scoreboard{}, tc.err)
			rec := get(newRouter(fp), "/sports/nfl/scoreboard")
			if rec.Code != tc.want {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			var body struct {
				Errors []struct {
					Title  string `json:"title"`
					Status string `json:"status"`
				} `json:"errors"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Errors) == 0 {
				t.Fatalf("body: %v %s", err, rec.Body)
			}
			if body.Errors[0].Title != tc.title {
				t.Fatalf("title = %q", body.Errors[0].Title)
			}
		})
	}
}
