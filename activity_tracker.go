package main

import "time"

// ActivityTracker combines IdleDetector and StatusSynthesizer to build a unified
// view of user activity: how long they've been sitting, working, and whether all
// Claude sessions are busy.
type ActivityTracker struct {
	idle   IdleDetector
	status *StatusSynthesizer

	// Cumulative state
	sittingDuration time.Duration
	workingDuration time.Duration
	busyDuration    time.Duration

	// Edge detection for all-busy
	wasAllBusy   bool
	allBusySince time.Time

	// Sitting detection
	sittingStart     time.Time
	lastActivityTime time.Time

	// Active detection (internal)
	isUserActive bool

	// Break tracking
	lastBreakTime   time.Time
	lastBreakType   BreakType
	lastDismissTime time.Time
	breakInProgress bool

	// Day rollover
	currentDay int
	dayChanged bool
}

// NewActivityTracker creates a new ActivityTracker with the given idle detector
// and status synthesizer.
func NewActivityTracker(idle IdleDetector, status *StatusSynthesizer) *ActivityTracker {
	now := time.Now()
	return &ActivityTracker{
		idle:             idle,
		status:           status,
		sittingStart:     now,
		lastActivityTime: now,
		currentDay:       now.YearDay(),
	}
}

// Update is called every frame from the game loop. dt is the frame delta in seconds.
func (a *ActivityTracker) Update(dt float32) {
	now := time.Now()
	delta := time.Duration(float64(dt) * float64(time.Second))

	// Check day rollover
	today := now.YearDay()
	if today != a.currentDay {
		a.currentDay = today
		a.dayChanged = true
	}

	// Poll idle detector
	idleDur, idleAvailable := a.idle.IdleDuration()

	// Determine if user is active
	if idleAvailable {
		a.isUserActive = idleDur < 30*time.Second
		// Reset sitting if idle for 5+ minutes
		if idleDur >= 5*time.Minute {
			a.sittingStart = now
			a.sittingDuration = 0
		} else {
			a.sittingDuration = now.Sub(a.sittingStart)
		}
		a.lastActivityTime = now
	} else {
		// Fallback: use StatusSynthesizer. If there are active sessions,
		// user is probably at desk. If no activity for 5+ min, assume away.
		status := a.status.Snapshot()
		if status.ActiveSessions > 0 {
			a.lastActivityTime = now
		}
		sinceActivity := now.Sub(a.lastActivityTime)
		if sinceActivity >= 5*time.Minute {
			a.sittingStart = now
			a.sittingDuration = 0
		} else {
			a.sittingDuration = now.Sub(a.sittingStart)
		}
	}

	// Working duration always increments (reset by RecordBreak)
	a.workingDuration += delta

	// Track all-busy duration
	status := a.status.Snapshot()
	allBusy := status.ActiveSessions > 0 && status.BusySessions == status.ActiveSessions
	if allBusy {
		if !a.wasAllBusy {
			// false→true transition: start timing
			a.allBusySince = now
			a.busyDuration = 0
		} else {
			a.busyDuration = now.Sub(a.allBusySince)
		}
	} else {
		a.busyDuration = 0
	}
	a.wasAllBusy = allBusy
}

// Snapshot returns a point-in-time view of user activity.
func (a *ActivityTracker) Snapshot() ActivitySnapshot {
	status := a.status.Snapshot()
	allBusy := status.ActiveSessions > 0 && status.BusySessions == status.ActiveSessions
	return ActivitySnapshot{
		SittingDuration: a.sittingDuration,
		WorkingDuration: a.workingDuration,
		AllSessionsBusy: allBusy,
		BusyDuration:    a.busyDuration,
		IsUserActive:    time.Since(a.lastActivityTime) < 30*time.Second,
		LastBreakTime:   a.lastBreakTime,
		LastBreakType:   a.lastBreakType,
		LastDismissTime: a.lastDismissTime,
		BreakInProgress: a.breakInProgress,
	}
}

// StartBreak marks a break as in progress.
func (a *ActivityTracker) StartBreak() {
	a.breakInProgress = true
}

// RecordBreak records a completed break. It resets workingDuration and, for
// BreakStandUp, also resets sittingDuration.
func (a *ActivityTracker) RecordBreak(breakType BreakType) {
	now := time.Now()
	a.lastBreakTime = now
	a.lastBreakType = breakType
	a.workingDuration = 0
	if breakType == BreakStandUp {
		a.sittingDuration = 0
		a.sittingStart = now
	}
	a.breakInProgress = false
}

// RecordDismiss records when the user dismisses a break prompt.
// It sets lastDismissTime which starts the cooldown period.
func (a *ActivityTracker) RecordDismiss() {
	a.lastDismissTime = time.Now()
	a.breakInProgress = false
}

// CancelBreak clears the in-progress break state without setting lastDismissTime.
// Use this for auto-dismisses (Claude stopped working), where no cooldown penalty
// should be applied — the user never saw or interacted with the prompt.
func (a *ActivityTracker) CancelBreak() {
	a.breakInProgress = false
}

// DayChanged returns true once after midnight rollover, then resets.
func (a *ActivityTracker) DayChanged() bool {
	if a.dayChanged {
		a.dayChanged = false
		return true
	}
	return false
}
