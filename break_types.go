package main

import "time"

// BreakType represents the kind of break to take
type BreakType int

const (
	BreakNone       BreakType = iota // no break needed
	BreakMicrobreak                  // 30s stretch, stand-up reminder
	BreakFull                        // full exercise session
	BreakStandUp                     // "stand up" reminder (health override)
)

// BreakDecision is the output of BreakScheduler.Evaluate()
type BreakDecision struct {
	Type   BreakType
	Reason string // human-readable: "20 min working", "90 min sitting"
}

// ActivitySnapshot is a point-in-time view of user activity.
// Value type — safe to copy, no pointers.
type ActivitySnapshot struct {
	SittingDuration time.Duration // time at desk since last long idle
	WorkingDuration time.Duration // time since last exercise/microbreak
	AllSessionsBusy bool          // all Claude sessions working right now
	BusyDuration    time.Duration // how long all-busy state has persisted continuously
	IsUserActive    bool          // recent keyboard/mouse or session activity
	LastBreakTime   time.Time     // when user last did any break
	LastBreakType   BreakType     // what kind of break it was
	LastDismissTime time.Time     // when user last dismissed a prompt
	BreakInProgress bool          // true between StartBreak() and exercise completion
}

// String returns a human-readable name for the break type
func (b BreakType) String() string {
	switch b {
	case BreakNone:
		return "none"
	case BreakMicrobreak:
		return "microbreak"
	case BreakFull:
		return "full"
	case BreakStandUp:
		return "stand-up"
	default:
		return "unknown"
	}
}
