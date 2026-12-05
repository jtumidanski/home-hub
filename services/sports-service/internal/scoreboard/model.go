package scoreboard

import (
	"fmt"
	"time"
)

// WeekRef identifies a week of a season. Comparable, so usable as a cache key.
type WeekRef struct {
	Season     int
	SeasonType int
	Week       int
}

func (r WeekRef) IsZero() bool { return r == WeekRef{} }

func (r WeekRef) String() string {
	return fmt.Sprintf("%d-%d-%d", r.Season, r.SeasonType, r.Week)
}

type CalendarWeek struct {
	Ref             WeekRef
	Label           string
	SeasonTypeLabel string
	Start           time.Time
	End             time.Time
}

type TeamLine struct {
	abbreviation string
	name         string
	displayName  string
	logoURL      *string
	record       *string
	score        *int
	winner       *bool
}

func (t TeamLine) Abbreviation() string { return t.abbreviation }
func (t TeamLine) Name() string         { return t.name }
func (t TeamLine) DisplayName() string  { return t.displayName }
func (t TeamLine) LogoURL() *string     { return t.logoURL }
func (t TeamLine) Record() *string      { return t.record }
func (t TeamLine) Score() *int          { return t.score }
func (t TeamLine) Winner() *bool        { return t.winner }

type Game struct {
	id           string
	kickoff      time.Time
	state        GameState
	statusDetail string
	period       *int
	displayClock *string
	away         TeamLine
	home         TeamLine
	venue        *string
	broadcast    *string
	boxScoreURL  *string
	espnURL      *string
}

func (g Game) Id() string            { return g.id }
func (g Game) Kickoff() time.Time    { return g.kickoff }
func (g Game) State() GameState      { return g.state }
func (g Game) StatusDetail() string  { return g.statusDetail }
func (g Game) Period() *int          { return g.period }
func (g Game) DisplayClock() *string { return g.displayClock }
func (g Game) Away() TeamLine        { return g.away }
func (g Game) Home() TeamLine        { return g.home }
func (g Game) Venue() *string        { return g.venue }
func (g Game) Broadcast() *string    { return g.broadcast }
func (g Game) BoxScoreURL() *string  { return g.boxScoreURL }
func (g Game) ESPNURL() *string      { return g.espnURL }

type Scoreboard struct {
	week       CalendarWeek
	previous   *WeekRef
	next       *WeekRef
	teamsOnBye []string
	games      []Game
	calendar   []CalendarWeek
}

func (s Scoreboard) Week() CalendarWeek { return s.week }
func (s Scoreboard) Previous() *WeekRef { return s.previous }
func (s Scoreboard) Next() *WeekRef     { return s.next }

func (s Scoreboard) TeamsOnBye() []string {
	return append([]string{}, s.teamsOnBye...)
}

func (s Scoreboard) Games() []Game {
	return append([]Game{}, s.games...)
}

func (s Scoreboard) Calendar() []CalendarWeek {
	return append([]CalendarWeek{}, s.calendar...)
}
