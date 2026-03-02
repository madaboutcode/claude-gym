package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// drainEventsUntil reads from ch until the deadline, returning all events received.
// It stops early if the channel is closed.
func drainEventsUntil(ch chan Event, deadline time.Duration) []Event {
	var collected []Event
	timer := time.After(deadline)
	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				return collected
			}
			collected = append(collected, evt)
		case <-timer:
			return collected
		}
	}
}

// waitForEventType drains the Events channel until it sees an event of the given
// type or the timeout expires. Returns true if the event was seen.
func waitForEventType(ch chan Event, want EventType, timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				return false
			}
			if evt.Type == want {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// noEventOfType drains for duration and returns true if EventType was NOT seen.
func noEventOfType(ch chan Event, unwanted EventType, duration time.Duration) bool {
	deadline := time.After(duration)
	for {
		select {
		case evt, ok := <-ch:
			if !ok {
				return true
			}
			if evt.Type == unwanted {
				return false
			}
		case <-deadline:
			return true
		}
	}
}

// makeSubdir creates a subdirectory inside base and returns its path.
func makeSubdir(t *testing.T, base, name string) string {
	t.Helper()
	sub := filepath.Join(base, name)
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("makeSubdir %s: %v", name, err)
	}
	return sub
}

// writeJSONLFile creates (or overwrites) a .jsonl file at path with the given lines.
func writeJSONLFile(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("writeJSONLFile create %s: %v", path, err)
	}
	defer f.Close()
	for _, line := range lines {
		f.WriteString(line + "\n")
	}
}

// appendJSONLFile appends lines to an existing .jsonl file.
func appendJSONLFile(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("appendJSONLFile open %s: %v", path, err)
	}
	defer f.Close()
	for _, line := range lines {
		f.WriteString(line + "\n")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_CreatesTracker
//
// GUARANTEE: Events from a new .jsonl file are forwarded to the Events channel.
// Proof: Start SessionManager on temp dir. Create a subdirectory. Write an
// assistant tool_use line to a .jsonl file in that subdir. The EventBash event
// must appear on the Events channel.
// ─────────────────────────────────────────────────────────
func TestSessionManager_CreatesTracker(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-001")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	// Give the watcher a moment to initialize.
	time.Sleep(50 * time.Millisecond)

	// Write an assistant Bash tool_use line to a new .jsonl file.
	target := filepath.Join(sub, "session.jsonl")
	writeJSONLFile(t, target,
		makeAssistantToolUse("Bash", "tu-1", map[string]any{"command": "ls"}),
	)

	// GUARANTEE: EventBash must appear on the Events channel.
	if !waitForEventType(sm.Events, EventBash, 3*time.Second) {
		t.Error("CREATES_TRACKER: expected EventBash on Events channel, got nothing within timeout")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_IgnoresPreStartFiles
//
// GUARANTEE: POST_START_ONLY — files whose modtime predates startTime are ignored.
// Proof: Set startTime to 1 hour in the future. Create and modify a .jsonl file.
// The file's modtime (now) is before startTime (now+1h), so no tracker is created
// and no events appear on the channel.
// ─────────────────────────────────────────────────────────
func TestSessionManager_IgnoresPreStartFiles(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-old")

	sm := NewSessionManager(base)
	// Advance startTime to the future so any file created now has modtime < startTime.
	sm.startTime = time.Now().Add(1 * time.Hour)

	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	// Write a .jsonl file now — its modtime will be before sm.startTime.
	target := filepath.Join(sub, "session-old.jsonl")
	writeJSONLFile(t, target,
		makeAssistantToolUse("Bash", "tu-1", map[string]any{"command": "ls"}),
	)

	// POST_START_ONLY: no event should appear.
	if !noEventOfType(sm.Events, EventBash, 500*time.Millisecond) {
		t.Error("POST_START_ONLY: received unexpected event for file modified before startTime")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_AggregateTrigger
//
// GUARANTEE: AGGREGATE_TRIGGER — EventAllSessionsBusy fires when all
// non-dormant sessions are in ClaudeWorking state.
// Proof: Two JSONL files in two subdirs, both get assistant tool_use lines
// (Bash). Both sessions transition to ClaudeWorking. EventAllSessionsBusy
// must appear on the Events channel.
// ─────────────────────────────────────────────────────────
func TestSessionManager_AggregateTrigger(t *testing.T) {
	base := t.TempDir()
	sub1 := makeSubdir(t, base, "project-a")
	sub2 := makeSubdir(t, base, "project-b")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	file1 := filepath.Join(sub1, "session-a.jsonl")
	file2 := filepath.Join(sub2, "session-b.jsonl")

	// Write a tool_use to file1 first → first session ClaudeWorking, second not yet tracked.
	writeJSONLFile(t, file1,
		makeAssistantToolUse("Bash", "tu-a1", map[string]any{"command": "make"}),
	)

	// Small delay to let the first notification process.
	time.Sleep(100 * time.Millisecond)

	// Write a tool_use to file2 → second session also ClaudeWorking.
	// This should trigger the aggregate.
	writeJSONLFile(t, file2,
		makeAssistantToolUse("Bash", "tu-b1", map[string]any{"command": "go build"}),
	)

	// AGGREGATE_TRIGGER: EventAllSessionsBusy must appear.
	if !waitForEventType(sm.Events, EventAllSessionsBusy, 3*time.Second) {
		t.Error("AGGREGATE_TRIGGER: expected EventAllSessionsBusy when all sessions ClaudeWorking, got nothing")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_EdgeTriggered
//
// GUARANTEE: EDGE_TRIGGERED — EventAllSessionsBusy fires only once per
// false→true transition, not continuously.
// Proof: After the aggregate fires once, write more tool_use lines to both
// sessions (keeping them in ClaudeWorking). No second EventAllSessionsBusy
// should be emitted.
// ─────────────────────────────────────────────────────────
func TestSessionManager_EdgeTriggered(t *testing.T) {
	base := t.TempDir()
	sub1 := makeSubdir(t, base, "project-e1")
	sub2 := makeSubdir(t, base, "project-e2")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	file1 := filepath.Join(sub1, "session-e1.jsonl")
	file2 := filepath.Join(sub2, "session-e2.jsonl")

	// Get both sessions into ClaudeWorking state.
	writeJSONLFile(t, file1,
		makeAssistantToolUse("Bash", "tu-e1a", map[string]any{"command": "make"}),
	)
	time.Sleep(100 * time.Millisecond)
	writeJSONLFile(t, file2,
		makeAssistantToolUse("Bash", "tu-e2a", map[string]any{"command": "go test"}),
	)

	// Wait for the first (and only) EventAllSessionsBusy.
	if !waitForEventType(sm.Events, EventAllSessionsBusy, 3*time.Second) {
		t.Fatal("EDGE_TRIGGERED: pre-condition failed — first EventAllSessionsBusy never arrived")
	}

	// Now append more tool_use lines — sessions remain ClaudeWorking.
	appendJSONLFile(t, file1,
		makeAssistantToolUse("Read", "tu-e1b", map[string]any{"file_path": "/tmp/x"}),
	)
	appendJSONLFile(t, file2,
		makeAssistantToolUse("Read", "tu-e2b", map[string]any{"file_path": "/tmp/y"}),
	)

	// EDGE_TRIGGERED: no second EventAllSessionsBusy should appear.
	if !noEventOfType(sm.Events, EventAllSessionsBusy, 500*time.Millisecond) {
		t.Error("EDGE_TRIGGERED: received duplicate EventAllSessionsBusy — trigger should fire only once per false→true transition")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_UserNeededBlocks
//
// GUARANTEE: EventAllSessionsBusy does NOT fire when any session is in
// UserNeeded state.
// Proof: Session A gets a tool_use (ClaudeWorking). Session B gets a user
// prompt (UserNeeded). Aggregate must NOT fire.
// ─────────────────────────────────────────────────────────
func TestSessionManager_UserNeededBlocks(t *testing.T) {
	base := t.TempDir()
	sub1 := makeSubdir(t, base, "project-u1")
	sub2 := makeSubdir(t, base, "project-u2")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	file1 := filepath.Join(sub1, "session-u1.jsonl")
	file2 := filepath.Join(sub2, "session-u2.jsonl")

	// Session 1: start with a tool_use so it exists as ClaudeWorking,
	// then transition it to UserNeeded via a user prompt.
	// This ensures session 1 is tracked before session 2 appears.
	writeJSONLFile(t, file1,
		makeAssistantToolUse("Bash", "tu-u1", map[string]any{"command": "make"}),
	)
	time.Sleep(100 * time.Millisecond)
	// Drain any EventAllSessionsBusy that fired when session1 was alone and ClaudeWorking.
	drainEventsUntil(sm.Events, 50*time.Millisecond)

	// Now push session 1 to UserNeeded.
	appendJSONLFile(t, file1,
		makeUserPrompt("Are you done?"),
	)
	time.Sleep(100 * time.Millisecond)

	// Session 2: ClaudeWorking via Bash tool_use.
	// At this point session1=UserNeeded, session2=ClaudeWorking → NOT all busy.
	writeJSONLFile(t, file2,
		makeAssistantToolUse("Bash", "tu-u2", map[string]any{"command": "go build"}),
	)

	// USER_NEEDED_BLOCKS: aggregate must NOT fire because session 1 is UserNeeded.
	if !noEventOfType(sm.Events, EventAllSessionsBusy, 500*time.Millisecond) {
		t.Error("USER_NEEDED_BLOCKS: EventAllSessionsBusy fired when a session is UserNeeded — should not trigger")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_DormancySweep
//
// GUARANTEE: DORMANCY_EXCLUDED — dormant sessions are invisible to the
// aggregate trigger. A single non-dormant ClaudeWorking session is sufficient
// to fire the trigger, even if other sessions are dormant.
//
// This test exercises evaluateAggregate() directly by manipulating tracker
// state in sm.sessions, avoiding the need to wait 30 minutes.
// ─────────────────────────────────────────────────────────
func TestSessionManager_DormancySweep(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-d1")

	sm := NewSessionManager(base)

	// Inject a dormant tracker BEFORE Start() — avoids data race with run() goroutine.
	// Simulates a session that was active long ago and timed out.
	dormantPath := filepath.Join(sub, "dormant-session.jsonl")
	dormantTracker := NewSessionTracker(dormantPath)
	dormantTracker.state.Status = SessionDormant
	dormantTracker.state.LastEventTime = time.Now().Add(-60 * time.Minute)
	sm.sessions[dormantPath] = dormantTracker

	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	// Now create a real active session (ClaudeWorking) via a file write.
	activePath := filepath.Join(sub, "active-session.jsonl")
	writeJSONLFile(t, activePath,
		makeAssistantToolUse("Bash", "tu-d1", map[string]any{"command": "ls"}),
	)

	// DORMANCY_EXCLUDED: EventAllSessionsBusy should fire because:
	//   - dormant session is excluded from aggregate
	//   - active session is ClaudeWorking
	//   - at least 1 non-dormant session exists
	if !waitForEventType(sm.Events, EventAllSessionsBusy, 3*time.Second) {
		t.Error("DORMANCY_EXCLUDED: expected EventAllSessionsBusy when only non-dormant session is ClaudeWorking, got nothing")
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_EdgeTriggerReset
//
// GUARANTEE: After EventAllSessionsBusy fires and a session transitions to
// UserNeeded (resetting lastAllBusy), the trigger fires again when all
// sessions return to ClaudeWorking.
// ─────────────────────────────────────────────────────────
func TestSessionManager_EdgeTriggerReset(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-r1")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	file1 := filepath.Join(sub, "session-r1.jsonl")

	// Phase 1: ClaudeWorking → triggers EventAllSessionsBusy
	writeJSONLFile(t, file1,
		makeAssistantToolUse("Bash", "tu-r1a", map[string]any{"command": "make"}),
	)
	if !waitForEventType(sm.Events, EventAllSessionsBusy, 3*time.Second) {
		t.Fatal("EDGE_RESET: pre-condition failed — first EventAllSessionsBusy never arrived")
	}

	// Phase 2: UserNeeded → resets lastAllBusy to false
	appendJSONLFile(t, file1,
		makeUserPrompt("what happened?"),
	)
	// Drain events from the UserNeeded transition
	time.Sleep(100 * time.Millisecond)
	drainEventsUntil(sm.Events, 200*time.Millisecond)

	// Phase 3: ClaudeWorking again → should fire EventAllSessionsBusy a second time
	appendJSONLFile(t, file1,
		makeAssistantToolUse("Bash", "tu-r1b", map[string]any{"command": "go test"}),
	)
	if !waitForEventType(sm.Events, EventAllSessionsBusy, 3*time.Second) {
		t.Error("EDGE_RESET: expected second EventAllSessionsBusy after reset via UserNeeded, got nothing")
	}
}
