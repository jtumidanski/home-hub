// Package sleeper builds Sleeper box-score URLs from scoreboard data.
package sleeper

import (
	"strings"
	"time"
	_ "time/tzdata"
)

var newYork = mustLoadNewYork()

func mustLoadNewYork() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic("sleeper: America/New_York unavailable: " + err.Error())
	}
	return loc
}

// TeamRef identifies a team by ESPN abbreviation and nickname.
type TeamRef struct {
	ESPNAbbr string
	Nickname string
}

// BoxScoreURL returns the Sleeper box-score URL for a game, or ("", false)
// when either team's abbreviation is unknown.
func BoxScoreURL(away, home TeamRef, kickoff time.Time) (string, bool) {
	a, ok := espnToSleeper[away.ESPNAbbr]
	if !ok {
		return "", false
	}
	h, ok := espnToSleeper[home.ESPNAbbr]
	if !ok {
		return "", false
	}
	return "https://sleeper.com/nfl/scores/" + a + "-" + nickToken(away.Nickname) +
		"-" + h + "-" + nickToken(home.Nickname) + "-" + kickoff.In(newYork).Format("2006-01-02"), true
}

func nickToken(s string) string {
	var b strings.Builder
	for _, f := range strings.Fields(strings.ToLower(s)) {
		var w strings.Builder
		for _, r := range f {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				w.WriteRune(r)
			}
		}
		if w.Len() == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('-')
		}
		b.WriteString(w.String())
	}
	return b.String()
}
