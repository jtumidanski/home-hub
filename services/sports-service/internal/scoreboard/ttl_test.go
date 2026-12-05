package scoreboard

import (
	"testing"
	"time"
)

type gameAt struct {
	state   GameState
	kickoff time.Time
}

func sbWith(t *testing.T, gs ...gameAt) Scoreboard {
	t.Helper()
	var games []Game
	for i, g := range gs {
		tl, err := NewTeamLineBuilder().SetAbbreviation("AAA").Build()
		if err != nil {
			t.Fatal(err)
		}
		game, err := NewGameBuilder().SetId(string(rune('a' + i))).SetKickoff(g.kickoff).SetState(g.state).SetAway(tl).SetHome(tl).Build()
		if err != nil {
			t.Fatal(err)
		}
		games = append(games, game)
	}
	sb, err := NewBuilder().SetWeek(CalendarWeek{Ref: WeekRef{2026, 2, 13}}).SetGames(games).Build()
	if err != nil {
		t.Fatal(err)
	}
	return sb
}

func TestTTLFor(t *testing.T) {
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		games   []gameAt
		current bool
		want    time.Duration
	}{
		{"in progress", []gameAt{{StateInProgress, now.Add(-time.Hour)}}, false, LiveTTL},
		{"halftime beats current", []gameAt{{StateHalftime, now.Add(-2 * time.Hour)}, {StateFinal, now.Add(-30 * time.Hour)}}, true, LiveTTL},
		{"scheduled past kickoff", []gameAt{{StateScheduled, now.Add(-time.Hour)}}, false, LiveTTL},
		{"scheduled kickoff now", []gameAt{{StateScheduled, now}}, false, LiveTTL},
		{"scheduled kickoff exactly grace ago", []gameAt{{StateScheduled, now.Add(-KickoffGrace)}}, false, SettledTTL},
		{"all final current", []gameAt{{StateFinal, now.Add(-30 * time.Hour)}}, true, UpcomingTTL},
		{"future kickoff", []gameAt{{StateScheduled, now.Add(2 * time.Hour)}}, false, UpcomingTTL},
		{"all settled", []gameAt{{StateFinal, now.Add(-30 * time.Hour)}, {StatePostponed, now.Add(-30 * time.Hour)}, {StateCanceled, now.Add(-30 * time.Hour)}}, false, SettledTTL},
		{"empty", nil, false, SettledTTL},
		{"stuck scheduled", []gameAt{{StateScheduled, now.Add(-5 * time.Hour)}}, false, SettledTTL},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ttlFor(sbWith(t, tc.games...), tc.current, now); got != tc.want {
				t.Errorf("got %v want %v", got, tc.want)
			}
		})
	}
}
