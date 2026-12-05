package scoreboard

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTransform(t *testing.T) {
	ref := WeekRef{2026, 2, 13}
	start := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 9, 7, 59, 0, 0, time.UTC)
	kick := time.Date(2026, 12, 4, 1, 15, 0, 0, time.UTC)
	week := CalendarWeek{Ref: ref, Label: "Week 13", SeasonTypeLabel: "Regular Season", Start: start, End: end}

	away, err := NewTeamLineBuilder().SetAbbreviation("KC").Build()
	if err != nil {
		t.Fatal(err)
	}
	home, err := NewTeamLineBuilder().SetAbbreviation("LAR").Build()
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewGameBuilder().SetId("1").SetKickoff(kick).SetState(StateScheduled).SetAway(away).SetHome(home).Build()
	if err != nil {
		t.Fatal(err)
	}

	marshal := func(t *testing.T, sb Scoreboard) (RestModel, string) {
		t.Helper()
		rm, err := Transform(Result{Scoreboard: sb, FetchedAt: start})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(rm)
		if err != nil {
			t.Fatal(err)
		}
		return rm, string(b)
	}

	t.Run("scheduled game nulls", func(t *testing.T) {
		sb, err := NewBuilder().SetWeek(week).SetGames([]Game{g}).Build()
		if err != nil {
			t.Fatal(err)
		}
		rm, js := marshal(t, sb)
		if rm.GetID() != "2026-2-13" || rm.GetName() != "nfl-scoreboards" {
			t.Fatalf("id/name = %s/%s", rm.GetID(), rm.GetName())
		}
		for _, want := range []string{`"period":null`, `"displayClock":null`, `"winner":null`, `"boxScoreUrl":null`, `"previous":null`, `"kickoff":"2026-12-04T01:15:00Z"`, `"teamsOnBye":[]`} {
			if !strings.Contains(js, want) {
				t.Errorf("missing %s in %s", want, js)
			}
		}
	})

	t.Run("empty week", func(t *testing.T) {
		sb, err := NewBuilder().SetWeek(week).Build()
		if err != nil {
			t.Fatal(err)
		}
		_, js := marshal(t, sb)
		for _, want := range []string{`"teamsOnBye":[]`, `"games":[]`} {
			if !strings.Contains(js, want) {
				t.Errorf("missing %s in %s", want, js)
			}
		}
	})

	t.Run("slice", func(t *testing.T) {
		sb, _ := NewBuilder().SetWeek(week).Build()
		out, err := TransformSlice([]Result{{Scoreboard: sb}})
		if err != nil || len(out) != 1 {
			t.Fatalf("out=%v err=%v", out, err)
		}
	})
}
