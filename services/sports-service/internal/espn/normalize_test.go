package espn

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
)

func loadFixture(t *testing.T, name string) scoreboardResponse {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var r scoreboardResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return r
}

func normalizeFixture(t *testing.T, name string) (scoreboard.Scoreboard, *logtest.Hook) {
	t.Helper()
	l, hook := logtest.NewNullLogger()
	sb, err := normalize(l, loadFixture(t, name))
	if err != nil {
		t.Fatalf("normalize %s: %v", name, err)
	}
	return sb, hook
}

func gameByID(t *testing.T, sb scoreboard.Scoreboard, id string) scoreboard.Game {
	t.Helper()
	for _, g := range sb.Games() {
		if g.Id() == id {
			return g
		}
	}
	t.Fatalf("game %s not found", id)
	return scoreboard.Game{}
}

func wr(s, st, w int) *scoreboard.WeekRef {
	return &scoreboard.WeekRef{Season: s, SeasonType: st, Week: w}
}

func TestNormalizeWeekFinal(t *testing.T) {
	sb, _ := normalizeFixture(t, "week-final.json")
	if sb.Week().Ref != *wr(2026, 2, 12) || sb.Week().Label != "Week 12" || sb.Week().SeasonTypeLabel != "Regular Season" {
		t.Errorf("week = %+v", sb.Week())
	}
	if p := sb.Previous(); p == nil || *p != *wr(2026, 2, 11) {
		t.Errorf("previous = %v", p)
	}
	if n := sb.Next(); n == nil || *n != *wr(2026, 2, 13) {
		t.Errorf("next = %v", n)
	}
	if got := strings.Join(sb.TeamsOnBye(), ","); got != "BAL,IND,NYJ" {
		t.Errorf("bye = %s", got)
	}
	if len(sb.Games()) != 4 {
		t.Fatalf("games = %d", len(sb.Games()))
	}
	for _, g := range sb.Games() {
		if g.State() != scoreboard.StateFinal {
			t.Errorf("%s state = %s", g.Id(), g.State())
		}
		if g.Away().Score() == nil || g.Home().Score() == nil {
			t.Errorf("%s missing score", g.Id())
		}
		if g.Away().Winner() == nil || g.Home().Winner() == nil || *g.Away().Winner() == *g.Home().Winner() {
			t.Errorf("%s expected exactly one winner", g.Id())
		}
		if g.Period() != nil || g.DisplayClock() != nil {
			t.Errorf("%s period/clock should be nil", g.Id())
		}
		if g.BoxScoreURL() == nil || !strings.HasPrefix(*g.BoxScoreURL(), "https://sleeper.com/nfl/scores/") {
			t.Errorf("%s box score url = %v", g.Id(), g.BoxScoreURL())
		}
		if g.ESPNURL() == nil {
			t.Errorf("%s espn url nil", g.Id())
		}
	}
	g := gameByID(t, sb, "401873079")
	if g.Broadcast() == nil || *g.Broadcast() != "Netflix" {
		t.Errorf("broadcast = %v", g.Broadcast())
	}
	if g.Venue() == nil || *g.Venue() != "SoFi Stadium" {
		t.Errorf("venue = %v", g.Venue())
	}
	if g.Home().Score() == nil || *g.Home().Score() != 26 || *g.Home().Winner() != true {
		t.Errorf("home = %+v", g.Home())
	}
}

func TestNormalizeLive(t *testing.T) {
	sb, _ := normalizeFixture(t, "live.json")
	tests := []struct {
		id        string
		state     scoreboard.GameState
		period    *int
		clock     string
		away, hom *int
	}{
		{"900001", scoreboard.StateInProgress, ptr(3), "4:12", ptr(10), ptr(14)},
		{"900002", scoreboard.StateHalftime, nil, "", ptr(3), ptr(7)},
		{"900003", scoreboard.StateDelayed, nil, "", ptr(0), ptr(3)},
		{"900004", scoreboard.StatePostponed, nil, "", nil, nil},
		{"900005", scoreboard.StateCanceled, nil, "", nil, nil},
		{"900006", scoreboard.StateFinal, nil, "", ptr(17), ptr(20)},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			g := gameByID(t, sb, tc.id)
			if g.State() != tc.state {
				t.Errorf("state = %s, want %s", g.State(), tc.state)
			}
			if (g.Period() == nil) != (tc.period == nil) || (tc.period != nil && *g.Period() != *tc.period) {
				t.Errorf("period = %v", g.Period())
			}
			if tc.clock == "" && g.DisplayClock() != nil {
				t.Errorf("clock = %v, want nil", *g.DisplayClock())
			}
			if tc.clock != "" && (g.DisplayClock() == nil || *g.DisplayClock() != tc.clock) {
				t.Errorf("clock = %v", g.DisplayClock())
			}
			eqInt(t, "away score", g.Away().Score(), tc.away)
			eqInt(t, "home score", g.Home().Score(), tc.hom)
			if tc.state != scoreboard.StateFinal && (g.Away().Winner() != nil || g.Home().Winner() != nil) {
				t.Errorf("winner should be nil")
			}
		})
	}
	afc := gameByID(t, sb, "900006")
	if afc.BoxScoreURL() != nil {
		t.Errorf("AFC game box score url = %v, want nil", *afc.BoxScoreURL())
	}
}

func TestNormalizeMalformed(t *testing.T) {
	sb, hook := normalizeFixture(t, "malformed.json")
	if len(sb.Games()) != 1 || sb.Games()[0].Id() != "401873079" {
		t.Fatalf("games = %+v", sb.Games())
	}
	warns := 0
	for _, e := range hook.AllEntries() {
		if e.Level != logrus.WarnLevel {
			continue
		}
		if _, ok := e.Data["event_id"]; ok {
			if _, ok := e.Data["reason"]; !ok {
				t.Errorf("warn without reason: %+v", e.Data)
			}
			warns++
		}
	}
	if warns < 4 {
		t.Errorf("event warnings = %d, want >= 4", warns)
	}
}

func TestNormalizeNavigation(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		override *scoreboard.WeekRef
		wantPrev *scoreboard.WeekRef
		wantNext *scoreboard.WeekRef
	}{
		{"regular to postseason", "postseason-boundary.json", nil, wr(2026, 2, 17), wr(2026, 3, 1)},
		{"first preseason", "current.json", wr(2026, 1, 1), nil, wr(2026, 1, 2)},
		{"last preseason", "current.json", wr(2026, 1, 4), wr(2026, 1, 3), wr(2026, 2, 1)},
		{"first regular", "current.json", wr(2026, 2, 1), wr(2026, 1, 4), wr(2026, 2, 2)},
		{"last postseason", "current.json", wr(2026, 3, 4), wr(2026, 3, 3), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := loadFixture(t, tc.fixture)
			if tc.override != nil {
				r.Season.Type, r.Week.Number = tc.override.SeasonType, tc.override.Week
			}
			l, _ := logtest.NewNullLogger()
			sb, err := normalize(l, r)
			if err != nil {
				t.Fatal(err)
			}
			eqRef(t, "previous", sb.Previous(), tc.wantPrev)
			eqRef(t, "next", sb.Next(), tc.wantNext)
		})
	}
}

func TestNormalizeOffSeason(t *testing.T) {
	sb, _ := normalizeFixture(t, "offseason.json")
	if len(sb.Games()) != 0 {
		t.Errorf("games = %d", len(sb.Games()))
	}
	if sb.Previous() != nil || sb.Next() != nil {
		t.Errorf("prev/next should be nil")
	}
	if sb.Week().Label == "" {
		t.Errorf("label empty")
	}
}

func TestParseESPNTime(t *testing.T) {
	want := time.Date(2026, 12, 4, 1, 15, 0, 0, time.UTC)
	for _, in := range []string{"2026-12-04T01:15Z", "2026-12-04T01:15:00Z"} {
		got, err := parseESPNTime(in)
		if err != nil || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("parseESPNTime(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := parseESPNTime("garbage"); err == nil {
		t.Errorf("expected error for garbage")
	}
}

func ptr(i int) *int { return &i }

func eqInt(t *testing.T, what string, got, want *int) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func eqRef(t *testing.T, what string, got, want *scoreboard.WeekRef) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}
