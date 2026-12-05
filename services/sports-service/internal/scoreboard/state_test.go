package scoreboard

import "testing"

func TestGameStateHelpers(t *testing.T) {
	tests := []struct {
		state   GameState
		live    bool
		settled bool
	}{
		{StateScheduled, false, false},
		{StateInProgress, true, false},
		{StateHalftime, true, false},
		{StateDelayed, true, false},
		{StateFinal, false, true},
		{StatePostponed, false, true},
		{StateCanceled, false, true},
	}
	for _, tc := range tests {
		t.Run(string(tc.state), func(t *testing.T) {
			if got := tc.state.IsLive(); got != tc.live {
				t.Errorf("IsLive = %v, want %v", got, tc.live)
			}
			if got := tc.state.IsSettled(); got != tc.settled {
				t.Errorf("IsSettled = %v, want %v", got, tc.settled)
			}
		})
	}
}
