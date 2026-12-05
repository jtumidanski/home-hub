package sleeper

import (
	"strings"
	"testing"
	"time"
)

func TestBoxScoreURL(t *testing.T) {
	tests := []struct {
		name    string
		away    TeamRef
		home    TeamRef
		kickoff string
		want    string
		wantOK  bool
	}{
		{"PRD acceptance", TeamRef{"KC", "Chiefs"}, TeamRef{"LAR", "Rams"}, "2026-12-04T01:15:00Z", "https://sleeper.com/nfl/scores/kc-chiefs-lar-rams-2026-12-03", true},
		{"WSH override", TeamRef{"WSH", "Commanders"}, TeamRef{"DAL", "Cowboys"}, "2026-11-29T18:00:00Z", "https://sleeper.com/nfl/scores/was-commanders-dal-cowboys-2026-11-29", true},
		{"digits nickname", TeamRef{"SF", "49ers"}, TeamRef{"SEA", "Seahawks"}, "2026-10-04T20:25:00Z", "https://sleeper.com/nfl/scores/sf-49ers-sea-seahawks-2026-10-04", true},
		{"multi-word and junk", TeamRef{"NYG", " Big  Blue! "}, TeamRef{"NE", "Patriots"}, "2026-10-04T17:00:00Z", "https://sleeper.com/nfl/scores/nyg-big-blue-ne-patriots-2026-10-04", true},
		{"unknown team", TeamRef{"AFC", "AFC"}, TeamRef{"NFC", "NFC"}, "2026-10-04T17:00:00Z", "", false},
		{"DST end (EST after fallback)", TeamRef{"KC", "Chiefs"}, TeamRef{"DEN", "Broncos"}, "2026-11-02T04:30:00Z", "https://sleeper.com/nfl/scores/kc-chiefs-den-broncos-2026-11-01", true},
		{"DST end (EDT before fallback)", TeamRef{"KC", "Chiefs"}, TeamRef{"DEN", "Broncos"}, "2026-11-01T03:30:00Z", "https://sleeper.com/nfl/scores/kc-chiefs-den-broncos-2026-10-31", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k, err := time.Parse(time.RFC3339, tc.kickoff)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := BoxScoreURL(tc.away, tc.home, k)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestTableCoversAllTeams(t *testing.T) {
	abbrs := strings.Fields("ARI ATL BAL BUF CAR CHI CIN CLE DAL DEN DET GB HOU IND JAX KC LAC LAR LV MIA MIN NE NO NYG NYJ PHI PIT SEA SF TB TEN WSH")
	if len(abbrs) != 32 {
		t.Fatalf("expected 32 abbreviations, got %d", len(abbrs))
	}
	k := time.Date(2026, 10, 4, 17, 0, 0, 0, time.UTC)
	for _, a := range abbrs {
		tok := strings.ToLower(a)
		if a == "WSH" {
			tok = "was"
		}
		got, ok := BoxScoreURL(TeamRef{a, "x"}, TeamRef{"KC", "Chiefs"}, k)
		prefix := "https://sleeper.com/nfl/scores/" + tok + "-x-kc-chiefs-"
		if !ok || !strings.HasPrefix(got, prefix) {
			t.Errorf("%s: got (%q, %v), want prefix %q", a, got, ok, prefix)
		}
	}
	if len(espnToSleeper) != 33 {
		t.Errorf("len(espnToSleeper) = %d, want 33", len(espnToSleeper))
	}
}

func TestNewYorkLoadsWithoutSystemZoneinfo(t *testing.T) {
	t.Setenv("ZONEINFO", "/nonexistent")
	if _, err := time.LoadLocation("America/New_York"); err != nil {
		t.Fatal(err)
	}
}
