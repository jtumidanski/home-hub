// Package espn adapts ESPN's public NFL scoreboard feed to the scoreboard
// domain model.
package espn

// scoreboardResponse covers only the ESPN fields the service relies on.
type scoreboardResponse struct {
	Leagues []league `json:"leagues"`
	Season  season   `json:"season"`
	Week    week     `json:"week"`
	Events  []event  `json:"events"`
}

type league struct {
	Calendar []calendarBlock `json:"calendar"`
}

// calendarBlock is one season type (Preseason, Regular Season, ...). ESPN
// emits value as a string.
type calendarBlock struct {
	Label   string          `json:"label"`
	Value   string          `json:"value"`
	Entries []calendarEntry `json:"entries"`
}

type calendarEntry struct {
	Label     string `json:"label"`
	Value     string `json:"value"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type season struct {
	Year int `json:"year"`
	Type int `json:"type"`
}

type week struct {
	Number     int       `json:"number"`
	TeamsOnBye []teamRef `json:"teamsOnBye"`
}

type teamRef struct {
	Abbreviation string `json:"abbreviation"`
}

type event struct {
	ID           string        `json:"id"`
	Date         string        `json:"date"`
	Status       *status       `json:"status"`
	Links        []link        `json:"links"`
	Competitions []competition `json:"competitions"`
}

type link struct {
	Rel  []string `json:"rel"`
	Href string   `json:"href"`
}

type status struct {
	Period       *int       `json:"period"`
	DisplayClock *string    `json:"displayClock"`
	Type         statusType `json:"type"`
}

type statusType struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	Completed   bool   `json:"completed"`
	ShortDetail string `json:"shortDetail"`
}

type competition struct {
	Venue       *venue       `json:"venue"`
	Broadcasts  []broadcast  `json:"broadcasts"`
	Competitors []competitor `json:"competitors"`
}

type venue struct {
	FullName string `json:"fullName"`
}

type broadcast struct {
	Names []string `json:"names"`
}

type competitor struct {
	HomeAway string   `json:"homeAway"`
	Score    *string  `json:"score"`
	Winner   *bool    `json:"winner"`
	Team     team     `json:"team"`
	Records  []record `json:"records"`
}

type record struct {
	Summary string `json:"summary"`
}

type team struct {
	Abbreviation     string  `json:"abbreviation"`
	Name             string  `json:"name"`
	ShortDisplayName string  `json:"shortDisplayName"`
	DisplayName      string  `json:"displayName"`
	Logo             *string `json:"logo"`
}
