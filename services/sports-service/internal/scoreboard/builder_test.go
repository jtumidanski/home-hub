package scoreboard

import (
	"errors"
	"testing"
	"time"
)

func validTeam(t *testing.T, abbr string) TeamLine {
	t.Helper()
	tl, err := NewTeamLineBuilder().SetAbbreviation(abbr).SetName(abbr).SetDisplayName(abbr).Build()
	if err != nil {
		t.Fatalf("team build: %v", err)
	}
	return tl
}

func TestBuilders(t *testing.T) {
	kick := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	okWeek := CalendarWeek{Ref: WeekRef{Season: 2026, SeasonType: 2, Week: 13}}

	tests := []struct {
		name    string
		build   func(t *testing.T) error
		wantErr error
	}{
		{"scoreboard zero week", func(t *testing.T) error {
			_, err := NewBuilder().Build()
			return err
		}, ErrInvalidWeek},
		{"scoreboard zero season", func(t *testing.T) error {
			_, err := NewBuilder().SetWeek(CalendarWeek{Ref: WeekRef{0, 2, 13}}).Build()
			return err
		}, ErrInvalidWeek},
		{"game missing id", func(t *testing.T) error {
			_, err := NewGameBuilder().SetKickoff(kick).SetAway(validTeam(t, "A")).SetHome(validTeam(t, "H")).Build()
			return err
		}, ErrMissingGameID},
		{"game missing kickoff", func(t *testing.T) error {
			_, err := NewGameBuilder().SetId("1").SetAway(validTeam(t, "A")).SetHome(validTeam(t, "H")).Build()
			return err
		}, ErrMissingKickoff},
		{"game missing away", func(t *testing.T) error {
			_, err := NewGameBuilder().SetId("1").SetKickoff(kick).SetHome(validTeam(t, "H")).Build()
			return err
		}, ErrMissingTeam},
		{"game missing home", func(t *testing.T) error {
			_, err := NewGameBuilder().SetId("1").SetKickoff(kick).SetAway(validTeam(t, "A")).Build()
			return err
		}, ErrMissingTeam},
		{"team missing abbreviation", func(t *testing.T) error {
			_, err := NewTeamLineBuilder().SetName("x").Build()
			return err
		}, ErrMissingTeam},
		{"valid game", func(t *testing.T) error {
			_, err := NewGameBuilder().SetId("1").SetKickoff(kick).SetAway(validTeam(t, "A")).SetHome(validTeam(t, "H")).Build()
			return err
		}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.build(t); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}

	t.Run("nil slices become empty non-nil", func(t *testing.T) {
		sb, err := NewBuilder().SetWeek(okWeek).Build()
		if err != nil {
			t.Fatal(err)
		}
		if sb.TeamsOnBye() == nil || len(sb.TeamsOnBye()) != 0 {
			t.Errorf("TeamsOnBye = %#v", sb.TeamsOnBye())
		}
		if sb.Games() == nil || len(sb.Games()) != 0 {
			t.Errorf("Games = %#v", sb.Games())
		}
		if sb.Calendar() == nil {
			t.Error("Calendar nil")
		}
	})

	t.Run("accessor mutation safety", func(t *testing.T) {
		g, err := NewGameBuilder().SetId("1").SetKickoff(kick).SetAway(validTeam(t, "A")).SetHome(validTeam(t, "H")).Build()
		if err != nil {
			t.Fatal(err)
		}
		in := []Game{g}
		sb, err := NewBuilder().SetWeek(okWeek).SetGames(in).Build()
		if err != nil {
			t.Fatal(err)
		}
		got := sb.Games()
		_ = append(got, g)
		got[0] = Game{}
		if len(sb.Games()) != 1 || sb.Games()[0].Id() != "1" {
			t.Error("Games() exposed internal state")
		}
		in[0] = Game{}
		if sb.Games()[0].Id() != "1" {
			t.Error("Build did not copy input slice")
		}
	})
}
