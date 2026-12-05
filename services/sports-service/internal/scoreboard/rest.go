package scoreboard

import (
	"fmt"
	"time"
)

type WeekRefRest struct {
	Season     int `json:"season"`
	SeasonType int `json:"seasonType"`
	Week       int `json:"week"`
}

type TeamRest struct {
	Abbreviation string  `json:"abbreviation"`
	Name         string  `json:"name"`
	DisplayName  string  `json:"displayName"`
	LogoURL      *string `json:"logoUrl"`
	Record       *string `json:"record"`
	Score        *int    `json:"score"`
	Winner       *bool   `json:"winner"`
}

type GameRest struct {
	Id           string    `json:"id"`
	Kickoff      time.Time `json:"kickoff"`
	State        string    `json:"state"`
	StatusDetail string    `json:"statusDetail"`
	Period       *int      `json:"period"`
	DisplayClock *string   `json:"displayClock"`
	Away         TeamRest  `json:"away"`
	Home         TeamRest  `json:"home"`
	Venue        *string   `json:"venue"`
	Broadcast    *string   `json:"broadcast"`
	BoxScoreURL  *string   `json:"boxScoreUrl"`
	ESPNURL      *string   `json:"espnUrl"`
}

type RestModel struct {
	Id              string       `json:"-"`
	Season          int          `json:"season"`
	SeasonType      int          `json:"seasonType"`
	SeasonTypeLabel string       `json:"seasonTypeLabel"`
	Week            int          `json:"week"`
	WeekLabel       string       `json:"weekLabel"`
	StartDate       time.Time    `json:"startDate"`
	EndDate         time.Time    `json:"endDate"`
	IsCurrent       bool         `json:"isCurrent"`
	Previous        *WeekRefRest `json:"previous"`
	Next            *WeekRefRest `json:"next"`
	TeamsOnBye      []string     `json:"teamsOnBye"`
	FetchedAt       time.Time    `json:"fetchedAt"`
	Stale           bool         `json:"stale"`
	Games           []GameRest   `json:"games"`
}

func (r RestModel) GetName() string { return "nfl-scoreboards" }
func (r RestModel) GetID() string   { return r.Id }
func (r *RestModel) SetID(id string) error {
	r.Id = id
	return nil
}

func Transform(r Result) (RestModel, error) {
	sb := r.Scoreboard
	w := sb.Week()

	games := make([]GameRest, 0, len(sb.games))
	for _, g := range sb.Games() {
		games = append(games, transformGame(g))
	}

	return RestModel{
		Id:              fmt.Sprintf("%d-%d-%d", w.Ref.Season, w.Ref.SeasonType, w.Ref.Week),
		Season:          w.Ref.Season,
		SeasonType:      w.Ref.SeasonType,
		SeasonTypeLabel: w.SeasonTypeLabel,
		Week:            w.Ref.Week,
		WeekLabel:       w.Label,
		StartDate:       w.Start.UTC(),
		EndDate:         w.End.UTC(),
		IsCurrent:       r.IsCurrent,
		Previous:        transformRef(sb.Previous()),
		Next:            transformRef(sb.Next()),
		TeamsOnBye:      sb.TeamsOnBye(),
		FetchedAt:       r.FetchedAt.UTC(),
		Stale:           r.Stale,
		Games:           games,
	}, nil
}

func TransformSlice(rs []Result) ([]RestModel, error) {
	out := make([]RestModel, 0, len(rs))
	for _, r := range rs {
		m, err := Transform(r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func transformRef(r *WeekRef) *WeekRefRest {
	if r == nil {
		return nil
	}
	return &WeekRefRest{Season: r.Season, SeasonType: r.SeasonType, Week: r.Week}
}

func transformGame(g Game) GameRest {
	return GameRest{
		Id:           g.Id(),
		Kickoff:      g.Kickoff().UTC(),
		State:        string(g.State()),
		StatusDetail: g.StatusDetail(),
		Period:       g.Period(),
		DisplayClock: g.DisplayClock(),
		Away:         transformTeam(g.Away()),
		Home:         transformTeam(g.Home()),
		Venue:        g.Venue(),
		Broadcast:    g.Broadcast(),
		BoxScoreURL:  g.BoxScoreURL(),
		ESPNURL:      g.ESPNURL(),
	}
}

func transformTeam(t TeamLine) TeamRest {
	return TeamRest{
		Abbreviation: t.Abbreviation(),
		Name:         t.Name(),
		DisplayName:  t.DisplayName(),
		LogoURL:      t.LogoURL(),
		Record:       t.Record(),
		Score:        t.Score(),
		Winner:       t.Winner(),
	}
}
