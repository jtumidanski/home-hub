package scoreboard

// GameState is the normalized lifecycle state of a game.
type GameState string

const (
	StateScheduled  GameState = "scheduled"
	StateInProgress GameState = "in_progress"
	StateHalftime   GameState = "halftime"
	StateDelayed    GameState = "delayed"
	StateFinal      GameState = "final"
	StatePostponed  GameState = "postponed"
	StateCanceled   GameState = "canceled"
)

// IsLive reports whether the game is currently being played (or briefly paused).
func (s GameState) IsLive() bool {
	return s == StateInProgress || s == StateHalftime || s == StateDelayed
}

// IsSettled reports whether the game's state will no longer change.
func (s GameState) IsSettled() bool {
	return s == StateFinal || s == StatePostponed || s == StateCanceled
}
