package scoreboard

import (
	"errors"
	"time"
)

var (
	ErrInvalidWeek    = errors.New("scoreboard week reference is invalid")
	ErrMissingGameID  = errors.New("game id is required")
	ErrMissingKickoff = errors.New("game kickoff is required")
	ErrMissingTeam    = errors.New("team abbreviation is required")
)

// TeamLineBuilder builds a TeamLine.
type TeamLineBuilder struct{ t TeamLine }

func NewTeamLineBuilder() *TeamLineBuilder { return &TeamLineBuilder{} }

func (b *TeamLineBuilder) SetAbbreviation(v string) *TeamLineBuilder {
	b.t.abbreviation = v
	return b
}
func (b *TeamLineBuilder) SetName(v string) *TeamLineBuilder        { b.t.name = v; return b }
func (b *TeamLineBuilder) SetDisplayName(v string) *TeamLineBuilder { b.t.displayName = v; return b }
func (b *TeamLineBuilder) SetLogoURL(v *string) *TeamLineBuilder    { b.t.logoURL = v; return b }
func (b *TeamLineBuilder) SetRecord(v *string) *TeamLineBuilder     { b.t.record = v; return b }
func (b *TeamLineBuilder) SetScore(v *int) *TeamLineBuilder         { b.t.score = v; return b }
func (b *TeamLineBuilder) SetWinner(v *bool) *TeamLineBuilder       { b.t.winner = v; return b }

func (b *TeamLineBuilder) Build() (TeamLine, error) {
	if b.t.abbreviation == "" {
		return TeamLine{}, ErrMissingTeam
	}
	return b.t, nil
}

// GameBuilder builds a Game.
type GameBuilder struct{ g Game }

func NewGameBuilder() *GameBuilder { return &GameBuilder{} }

func (b *GameBuilder) SetId(v string) *GameBuilder            { b.g.id = v; return b }
func (b *GameBuilder) SetKickoff(v time.Time) *GameBuilder    { b.g.kickoff = v; return b }
func (b *GameBuilder) SetState(v GameState) *GameBuilder      { b.g.state = v; return b }
func (b *GameBuilder) SetStatusDetail(v string) *GameBuilder  { b.g.statusDetail = v; return b }
func (b *GameBuilder) SetPeriod(v *int) *GameBuilder          { b.g.period = v; return b }
func (b *GameBuilder) SetDisplayClock(v *string) *GameBuilder { b.g.displayClock = v; return b }
func (b *GameBuilder) SetAway(v TeamLine) *GameBuilder        { b.g.away = v; return b }
func (b *GameBuilder) SetHome(v TeamLine) *GameBuilder        { b.g.home = v; return b }
func (b *GameBuilder) SetVenue(v *string) *GameBuilder        { b.g.venue = v; return b }
func (b *GameBuilder) SetBroadcast(v *string) *GameBuilder    { b.g.broadcast = v; return b }
func (b *GameBuilder) SetBoxScoreURL(v *string) *GameBuilder  { b.g.boxScoreURL = v; return b }
func (b *GameBuilder) SetESPNURL(v *string) *GameBuilder      { b.g.espnURL = v; return b }

func (b *GameBuilder) Build() (Game, error) {
	if b.g.id == "" {
		return Game{}, ErrMissingGameID
	}
	if b.g.kickoff.IsZero() {
		return Game{}, ErrMissingKickoff
	}
	if b.g.away.abbreviation == "" || b.g.home.abbreviation == "" {
		return Game{}, ErrMissingTeam
	}
	return b.g, nil
}

// Builder builds a Scoreboard.
type Builder struct{ s Scoreboard }

func NewBuilder() *Builder { return &Builder{} }

func (b *Builder) SetWeek(v CalendarWeek) *Builder       { b.s.week = v; return b }
func (b *Builder) SetPrevious(v *WeekRef) *Builder       { b.s.previous = v; return b }
func (b *Builder) SetNext(v *WeekRef) *Builder           { b.s.next = v; return b }
func (b *Builder) SetTeamsOnBye(v []string) *Builder     { b.s.teamsOnBye = v; return b }
func (b *Builder) SetGames(v []Game) *Builder            { b.s.games = v; return b }
func (b *Builder) SetCalendar(v []CalendarWeek) *Builder { b.s.calendar = v; return b }

func (b *Builder) Build() (Scoreboard, error) {
	r := b.s.week.Ref
	if r.Season <= 0 || r.SeasonType <= 0 || r.Week <= 0 {
		return Scoreboard{}, ErrInvalidWeek
	}
	s := b.s
	s.teamsOnBye = append([]string{}, b.s.teamsOnBye...)
	s.games = append([]Game{}, b.s.games...)
	s.calendar = append([]CalendarWeek{}, b.s.calendar...)
	return s, nil
}
