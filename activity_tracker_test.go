package main

import (
	"testing"
	"time"
)

// testIdleDetector is a controllable idle detector for tests.
type testIdleDetector struct {
	dur       time.Duration
	available bool
}

func (t *testIdleDetector) IdleDuration() (time.Duration, bool) { return t.dur, t.available }
func (t *testIdleDetector) Available() bool                     { return t.available }

// newTestSynthesizer creates a StatusSynthesizer with controllable session counts.
func newTestSynthesizer(active, busy int) *StatusSynthesizer {
	s := &StatusSynthesizer{}
	s.mu.Lock()
	s.status = ClaudeStatus{
		ActiveSessions: active,
		BusySessions:   busy,
	}
	s.mu.Unlock()
	return s
}

// setSynthesizerCounts updates an existing StatusSynthesizer's counts directly.
func setSynthesizerCounts(s *StatusSynthesizer, active, busy int) {
	s.mu.Lock()
	s.status.ActiveSessions = active
	s.status.BusySessions = busy
	s.mu.Unlock()
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_SittingResetsOnIdle
//
// GUARANTEE: When the idle detector reports 6+ minutes of idle time, the
// sittingDuration in the snapshot is near zero (reset happened).
// Proof: Set idle detector available=true, dur=6*time.Minute. Call Update().
// Assert SittingDuration < 1 second.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_SittingResetsOnIdle(t *testing.T) {
	idle := &testIdleDetector{dur: 6 * time.Minute, available: true}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	// Simulate some prior sitting time
	tracker.sittingStart = time.Now().Add(-10 * time.Minute)
	tracker.sittingDuration = 10 * time.Minute

	tracker.Update(0.016)

	snap := tracker.Snapshot()
	if snap.SittingDuration >= time.Second {
		t.Errorf("SittingDuration should be near zero after idle reset, got %v", snap.SittingDuration)
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_StandUpResetsBoth
//
// GUARANTEE: RecordBreak(BreakStandUp) resets both SittingDuration and
// WorkingDuration to zero.
// Proof: Accumulate some working + sitting time, then call RecordBreak(BreakStandUp).
// Assert both are 0 in the snapshot.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_StandUpResetsBoth(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	// Inject some duration state
	tracker.workingDuration = 45 * time.Minute
	tracker.sittingDuration = 90 * time.Minute

	tracker.RecordBreak(BreakStandUp)

	snap := tracker.Snapshot()
	if snap.WorkingDuration != 0 {
		t.Errorf("WorkingDuration = %v, want 0 after BreakStandUp", snap.WorkingDuration)
	}
	if snap.SittingDuration != 0 {
		t.Errorf("SittingDuration = %v, want 0 after BreakStandUp", snap.SittingDuration)
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_BusyFlicker
//
// GUARANTEE: BusyDuration resets when all-busy state is interrupted and
// restarts from zero when the state resumes.
// Proof: Set all sessions busy, call Update() a few times to build busyDuration.
// Switch to not-all-busy, call Update(). Switch back to all-busy, call Update().
// Assert BusyDuration was reset (very small, near zero).
// ─────────────────────────────────────────────────────────
func TestActivityTracker_BusyFlicker(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(2, 2) // all busy
	tracker := NewActivityTracker(idle, synth)

	// Build up some busy duration
	tracker.Update(1.0) // 1 second frame — starts the busy timer
	tracker.Update(1.0) // builds more duration

	snap := tracker.Snapshot()
	if snap.BusyDuration == 0 {
		t.Error("expected non-zero BusyDuration after all-busy updates")
	}

	// Break the all-busy state
	setSynthesizerCounts(synth, 2, 1) // not all busy
	tracker.Update(0.016)

	snap = tracker.Snapshot()
	if snap.BusyDuration != 0 {
		t.Errorf("BusyDuration should be 0 when not all-busy, got %v", snap.BusyDuration)
	}

	// Resume all-busy — busyDuration should restart from near zero
	setSynthesizerCounts(synth, 2, 2)
	tracker.Update(0.016)

	snap = tracker.Snapshot()
	// After one small frame, BusyDuration should be near zero (just restarted)
	if snap.BusyDuration >= time.Second {
		t.Errorf("BusyDuration should be near zero after flicker restart, got %v", snap.BusyDuration)
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_BreakInProgress
//
// GUARANTEE: StartBreak() sets BreakInProgress=true; RecordBreak() clears it.
// Proof: Call StartBreak(), verify snapshot BreakInProgress=true.
// Call RecordBreak(BreakFull), verify false.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_BreakInProgress(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	tracker.StartBreak()

	snap := tracker.Snapshot()
	if !snap.BreakInProgress {
		t.Error("expected BreakInProgress=true after StartBreak()")
	}

	tracker.RecordBreak(BreakFull)

	snap = tracker.Snapshot()
	if snap.BreakInProgress {
		t.Error("expected BreakInProgress=false after RecordBreak(BreakFull)")
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_CancelBreak_NoCooldown
//
// GUARANTEE: CancelBreak() clears BreakInProgress but does NOT set
// lastDismissTime — so no dismiss cooldown is started.
// Proof: Call StartBreak(). Record LastDismissTime before CancelBreak().
// Call CancelBreak(). Assert BreakInProgress=false and LastDismissTime
// is unchanged (still zero), confirming no cooldown was applied.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_CancelBreak_NoCooldown(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	tracker.StartBreak()

	snapBefore := tracker.Snapshot()
	if !snapBefore.BreakInProgress {
		t.Fatal("expected BreakInProgress=true after StartBreak()")
	}
	dismissTimeBefore := snapBefore.LastDismissTime

	tracker.CancelBreak()

	snapAfter := tracker.Snapshot()
	if snapAfter.BreakInProgress {
		t.Error("expected BreakInProgress=false after CancelBreak()")
	}
	if snapAfter.LastDismissTime != dismissTimeBefore {
		t.Errorf("expected LastDismissTime unchanged after CancelBreak(), was %v, got %v",
			dismissTimeBefore, snapAfter.LastDismissTime)
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_RecordDismiss_SetsCooldown
//
// GUARANTEE: RecordDismiss() sets LastDismissTime to a recent non-zero value,
// unlike CancelBreak() which leaves it untouched. This is the regression test
// confirming the two code paths differ.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_RecordDismiss_SetsCooldown(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	tracker.StartBreak()

	before := time.Now()
	tracker.RecordDismiss()
	after := time.Now()

	snap := tracker.Snapshot()
	if snap.BreakInProgress {
		t.Error("expected BreakInProgress=false after RecordDismiss()")
	}
	if snap.LastDismissTime.IsZero() {
		t.Error("expected LastDismissTime to be set after RecordDismiss(), got zero")
	}
	if snap.LastDismissTime.Before(before) || snap.LastDismissTime.After(after) {
		t.Errorf("LastDismissTime %v not within expected range [%v, %v]",
			snap.LastDismissTime, before, after)
	}
}

// ─────────────────────────────────────────────────────────
// TestActivityTracker_MidnightRollover
//
// GUARANTEE: DayChanged() returns true exactly once after the day number changes,
// then false on subsequent calls.
// Proof: Manually set currentDay to yesterday's day number. Call Update().
// Assert DayChanged() returns true once, then false.
// ─────────────────────────────────────────────────────────
func TestActivityTracker_MidnightRollover(t *testing.T) {
	idle := &testIdleDetector{dur: 0, available: false}
	synth := newTestSynthesizer(0, 0)
	tracker := NewActivityTracker(idle, synth)

	// Simulate that the tracker was created yesterday
	tracker.currentDay = time.Now().YearDay() - 1

	tracker.Update(0.016)

	if !tracker.DayChanged() {
		t.Error("expected DayChanged()=true after day rollover")
	}
	if tracker.DayChanged() {
		t.Error("expected DayChanged()=false on second call (flag should be cleared)")
	}
}
