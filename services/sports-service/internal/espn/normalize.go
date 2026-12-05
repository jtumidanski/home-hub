package espn

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/jtumidanski/home-hub/services/sports-service/internal/scoreboard"
	"github.com/jtumidanski/home-hub/services/sports-service/internal/sleeper"
)

// parseESPNTime parses ESPN's minute-precision UTC timestamps
// ("2026-12-04T01:15Z") as well as RFC 3339, returning UTC.
func parseESPNTime(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02T15:04Z07:00", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unparseable ESPN time %q", s)
}

// flattenCalendar returns the ordered list of weeks across all season types.
// Blocks without entries (Off Season) and unparseable entries are skipped.
func flattenCalendar(year int, blocks []calendarBlock) []scoreboard.CalendarWeek {
	type typed struct {
		seasonType int
		block      calendarBlock
	}
	var ts []typed
	for _, b := range blocks {
		st, err := strconv.Atoi(b.Value)
		if err != nil || len(b.Entries) == 0 {
			continue
		}
		ts = append(ts, typed{st, b})
	}
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].seasonType < ts[j].seasonType })

	out := make([]scoreboard.CalendarWeek, 0)
	for _, t := range ts {
		var weeks []scoreboard.CalendarWeek
		for _, e := range t.block.Entries {
			n, err := strconv.Atoi(e.Value)
			if err != nil {
				continue
			}
			start, err := parseESPNTime(e.StartDate)
			if err != nil {
				continue
			}
			end, err := parseESPNTime(e.EndDate)
			if err != nil {
				continue
			}
			weeks = append(weeks, scoreboard.CalendarWeek{
				Ref:             scoreboard.WeekRef{Season: year, SeasonType: t.seasonType, Week: n},
				Label:           e.Label,
				SeasonTypeLabel: t.block.Label,
				Start:           start,
				End:             end,
			})
		}
		sort.SliceStable(weeks, func(i, j int) bool { return weeks[i].Ref.Week < weeks[j].Ref.Week })
		out = append(out, weeks...)
	}
	return out
}

// currentWeek locates the response's week in the flattened calendar and
// returns it with its neighbors. When absent (e.g. off season) it falls back
// to a label derived from the matching block, with no neighbors.
func currentWeek(r scoreboardResponse, cal []scoreboard.CalendarWeek) (scoreboard.CalendarWeek, *scoreboard.WeekRef, *scoreboard.WeekRef) {
	ref := scoreboard.WeekRef{Season: r.Season.Year, SeasonType: r.Season.Type, Week: r.Week.Number}
	for i, w := range cal {
		if w.Ref != ref {
			continue
		}
		var prev, next *scoreboard.WeekRef
		if i > 0 {
			p := cal[i-1].Ref
			prev = &p
		}
		if i < len(cal)-1 {
			n := cal[i+1].Ref
			next = &n
		}
		return w, prev, next
	}
	cw := scoreboard.CalendarWeek{Ref: ref, Label: "Week " + strconv.Itoa(ref.Week)}
	if len(r.Leagues) > 0 {
		for _, b := range r.Leagues[0].Calendar {
			if v, err := strconv.Atoi(b.Value); err == nil && v == ref.SeasonType {
				cw.Label = b.Label
				cw.SeasonTypeLabel = b.Label
				break
			}
		}
	}
	return cw, nil, nil
}

func mapState(st statusType) scoreboard.GameState {
	if st.Completed {
		return scoreboard.StateFinal
	}
	switch st.Name {
	case "STATUS_SCHEDULED":
		return scoreboard.StateScheduled
	case "STATUS_IN_PROGRESS", "STATUS_END_PERIOD":
		return scoreboard.StateInProgress
	case "STATUS_HALFTIME":
		return scoreboard.StateHalftime
	case "STATUS_DELAYED", "STATUS_RAIN_DELAY":
		return scoreboard.StateDelayed
	case "STATUS_FINAL", "STATUS_FINAL_OVERTIME":
		return scoreboard.StateFinal
	case "STATUS_POSTPONED":
		return scoreboard.StatePostponed
	case "STATUS_CANCELED":
		return scoreboard.StateCanceled
	}
	switch st.State {
	case "in":
		return scoreboard.StateInProgress
	case "post":
		return scoreboard.StateFinal
	}
	return scoreboard.StateScheduled
}

func normalize(l logrus.FieldLogger, r scoreboardResponse) (scoreboard.Scoreboard, error) {
	var cal []scoreboard.CalendarWeek
	if len(r.Leagues) > 0 {
		cal = flattenCalendar(r.Season.Year, r.Leagues[0].Calendar)
	}
	cw, prev, next := currentWeek(r, cal)

	games := make([]scoreboard.Game, 0, len(r.Events))
	skipped := 0
	for _, e := range r.Events {
		g, err := normalizeEvent(e)
		if err != nil {
			skipped++
			l.WithFields(logrus.Fields{"event_id": e.ID, "reason": err.Error()}).Warn("Skipping malformed ESPN event.")
			continue
		}
		games = append(games, g)
	}
	if skipped > 0 {
		l.WithField("skipped", skipped).Warn("Skipped malformed ESPN events.")
	}

	bye := make([]string, 0, len(r.Week.TeamsOnBye))
	for _, t := range r.Week.TeamsOnBye {
		if t.Abbreviation != "" {
			bye = append(bye, t.Abbreviation)
		}
	}
	sort.Strings(bye)

	return scoreboard.NewBuilder().
		SetWeek(cw).
		SetPrevious(prev).
		SetNext(next).
		SetTeamsOnBye(bye).
		SetGames(games).
		SetCalendar(cal).
		Build()
}

func normalizeEvent(e event) (scoreboard.Game, error) {
	if e.ID == "" {
		return scoreboard.Game{}, errors.New("missing id")
	}
	kickoff, err := parseESPNTime(e.Date)
	if err != nil {
		return scoreboard.Game{}, errors.New("unparseable date")
	}
	if len(e.Competitions) == 0 {
		return scoreboard.Game{}, errors.New("missing competition")
	}
	if e.Status == nil {
		return scoreboard.Game{}, errors.New("missing status")
	}
	comp := e.Competitions[0]
	var home, away *competitor
	for i := range comp.Competitors {
		c := &comp.Competitors[i]
		switch c.HomeAway {
		case "home":
			if home != nil {
				return scoreboard.Game{}, errors.New("duplicate home competitor")
			}
			home = c
		case "away":
			if away != nil {
				return scoreboard.Game{}, errors.New("duplicate away competitor")
			}
			away = c
		}
	}
	if home == nil || away == nil {
		return scoreboard.Game{}, errors.New("missing home or away competitor")
	}

	state := mapState(e.Status.Type)
	hl, err := teamLine(*home, state)
	if err != nil {
		return scoreboard.Game{}, err
	}
	al, err := teamLine(*away, state)
	if err != nil {
		return scoreboard.Game{}, err
	}

	b := scoreboard.NewGameBuilder().
		SetId(e.ID).
		SetKickoff(kickoff).
		SetState(state).
		SetStatusDetail(e.Status.Type.ShortDetail).
		SetAway(al).
		SetHome(hl)

	if state == scoreboard.StateInProgress {
		b.SetPeriod(e.Status.Period).SetDisplayClock(e.Status.DisplayClock)
	}
	if comp.Venue != nil && comp.Venue.FullName != "" {
		v := comp.Venue.FullName
		b.SetVenue(&v)
	}
	b.SetBroadcast(broadcastNames(comp.Broadcasts))
	if url, ok := sleeper.BoxScoreURL(
		sleeper.TeamRef{ESPNAbbr: away.Team.Abbreviation, Nickname: nickname(away.Team)},
		sleeper.TeamRef{ESPNAbbr: home.Team.Abbreviation, Nickname: nickname(home.Team)},
		kickoff,
	); ok {
		b.SetBoxScoreURL(&url)
	}
	for _, lk := range e.Links {
		if hasRel(lk.Rel, "summary") && lk.Href != "" {
			href := lk.Href
			b.SetESPNURL(&href)
			break
		}
	}
	return b.Build()
}

func teamLine(c competitor, state scoreboard.GameState) (scoreboard.TeamLine, error) {
	b := scoreboard.NewTeamLineBuilder().
		SetAbbreviation(c.Team.Abbreviation).
		SetName(nickname(c.Team)).
		SetDisplayName(c.Team.DisplayName).
		SetLogoURL(c.Team.Logo)
	if len(c.Records) > 0 && c.Records[0].Summary != "" {
		s := c.Records[0].Summary
		b.SetRecord(&s)
	}
	switch state {
	case scoreboard.StateScheduled, scoreboard.StatePostponed, scoreboard.StateCanceled:
	default:
		if c.Score != nil {
			if n, err := strconv.Atoi(*c.Score); err == nil {
				b.SetScore(&n)
			}
		}
	}
	if state == scoreboard.StateFinal {
		w := c.Winner != nil && *c.Winner
		b.SetWinner(&w)
	}
	return b.Build()
}

func nickname(t team) string {
	if t.Name != "" {
		return t.Name
	}
	return t.ShortDisplayName
}

func broadcastNames(bs []broadcast) *string {
	seen := map[string]bool{}
	var names []string
	for _, b := range bs {
		for _, n := range b.Names {
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil
	}
	s := strings.Join(names, ", ")
	return &s
}

func hasRel(rels []string, want string) bool {
	for _, r := range rels {
		if r == want {
			return true
		}
	}
	return false
}
