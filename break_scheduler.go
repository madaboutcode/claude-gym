package main

import (
	"fmt"
	"time"
)

// EvaluateBreak is a pure function that decides whether to prompt a break.
// All state comes from the snapshot; all config from cfg. No side effects.
func EvaluateBreak(snapshot ActivitySnapshot, cfg HealthConfig, now time.Time) BreakDecision {
	// Gate 1: If a break is already in progress, don't trigger another
	if snapshot.BreakInProgress {
		return BreakDecision{Type: BreakNone, Reason: "break in progress"}
	}

	// Gate 2: All sessions must be busy (user is free)
	if !snapshot.AllSessionsBusy {
		return BreakDecision{Type: BreakNone, Reason: "not all sessions busy"}
	}

	// Gate 3: Sessions must have been busy long enough (threshold)
	if snapshot.BusyDuration < cfg.ClaudeBusyThreshold() {
		return BreakDecision{Type: BreakNone, Reason: "busy duration below threshold"}
	}

	// Cooldown check: respect dismiss cooldown (unless stand-up override)
	inCooldown := !snapshot.LastDismissTime.IsZero() &&
		now.Sub(snapshot.LastDismissTime) < cfg.CooldownAfterDismiss()

	// Priority 1: Stand-up (overrides cooldown — health trumps convenience)
	if snapshot.SittingDuration >= cfg.MaxSitting() {
		return BreakDecision{
			Type:   BreakStandUp,
			Reason: fmt.Sprintf("%d min sitting", int(snapshot.SittingDuration.Minutes())),
		}
	}

	// Cooldown blocks micro and full breaks
	if inCooldown {
		return BreakDecision{Type: BreakNone, Reason: "in cooldown after dismiss"}
	}

	// Priority 2: Full exercise
	if snapshot.WorkingDuration >= cfg.FullExerciseInterval() {
		return BreakDecision{
			Type:   BreakFull,
			Reason: fmt.Sprintf("%d min working", int(snapshot.WorkingDuration.Minutes())),
		}
	}

	// Priority 3: Microbreak
	if snapshot.WorkingDuration >= cfg.MicrobreakInterval() {
		return BreakDecision{
			Type:   BreakMicrobreak,
			Reason: fmt.Sprintf("%d min working", int(snapshot.WorkingDuration.Minutes())),
		}
	}

	return BreakDecision{Type: BreakNone, Reason: "no threshold exceeded"}
}
