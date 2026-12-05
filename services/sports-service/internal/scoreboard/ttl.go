package scoreboard

import "time"

const (
	LiveTTL       = 30 * time.Second
	UpcomingTTL   = 10 * time.Minute
	SettledTTL    = 6 * time.Hour
	NotFoundTTL   = 6 * time.Hour
	KickoffGrace  = 4 * time.Hour
	StaleLimit    = 24 * time.Hour
	CacheCapacity = 64
)

// ttlFor returns how long a scoreboard may be served from cache.
// Rules are evaluated in order of precedence.
func ttlFor(sb Scoreboard, isCurrentKey bool, now time.Time) time.Duration {
	hasFuture := false
	for _, g := range sb.games {
		if g.state.IsLive() {
			return LiveTTL
		}
		if g.state == StateScheduled {
			if !g.kickoff.After(now) && g.kickoff.After(now.Add(-KickoffGrace)) {
				return LiveTTL
			}
			if g.kickoff.After(now) {
				hasFuture = true
			}
		}
	}
	if isCurrentKey || hasFuture {
		return UpcomingTTL
	}
	return SettledTTL
}
