// SPDX-License-Identifier: Apache-2.0

package service

// State is a crawl lifecycle state (handoff section 5).
type State string

// States.
const (
	StateIdle      State = "idle"
	StateRunning   State = "running"
	StatePausing   State = "pausing"
	StatePaused    State = "paused"
	StateStopping  State = "stopping"
	StateAnalysing State = "analysing"
	StateComplete  State = "complete"
)

// States lists every state.
func States() []State {
	return []State{StateIdle, StateRunning, StatePausing, StatePaused, StateStopping, StateAnalysing, StateComplete}
}

// CanTransition reports whether the engine may move from one state to
// another. idle is a crawl file that is open but not crawling: new, or
// interrupted and not yet resumed.
func CanTransition(from, to State) bool {
	switch from {
	case StateIdle:
		return to == StateRunning || to == StateAnalysing
	case StateRunning:
		return to == StatePausing || to == StateStopping || to == StateAnalysing
	case StatePausing:
		return to == StatePaused || to == StateStopping
	case StatePaused:
		return to == StateRunning || to == StateStopping
	case StateStopping:
		return to == StateAnalysing
	case StateAnalysing:
		return to == StateComplete
	case StateComplete:
		// A complete crawl can be resumed with raised limits.
		return to == StateRunning
	}
	return false
}

// Terminal reports whether no work is in progress.
func (s State) Terminal() bool { return s == StateIdle || s == StatePaused || s == StateComplete }
