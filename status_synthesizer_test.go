package main

import (
	"path/filepath"
	"testing"
	"time"
)

// ─────────────────────────────────────────────────────────
// TestActivityFromEvent
//
// GUARANTEE: activityFromEvent maps each EventType to the correct ClaudeActivity.
// Proof: Table-driven test covering every documented mapping.
// ─────────────────────────────────────────────────────────
func TestActivityFromEvent(t *testing.T) {
	cases := []struct {
		eventType    EventType
		wantActivity ClaudeActivity
	}{
		{EventWriting, ActivityCoding},
		{EventBash, ActivityRunning},
		{EventThinking, ActivityThinking},
		{EventReading, ActivityThinking},
		{EventPlanStart, ActivityThinking},
		{EventSpawnAgent, ActivityThinking},
		{EventAskUser, ActivityWaiting},
		{EventTurnComplete, ActivityWaiting},
		{EventIdle, ActivityIdle},
		{EventSuccess, ActivityIdle},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.eventType.String(), func(t *testing.T) {
			got := activityFromEvent(tc.eventType)
			if got != tc.wantActivity {
				t.Errorf("activityFromEvent(%v) = %v, want %v", tc.eventType, got, tc.wantActivity)
			}
		})
	}
}

// String gives EventType a human-readable name for test output.
func (e EventType) String() string {
	switch e {
	case EventSystemInit:
		return "EventSystemInit"
	case EventThinking:
		return "EventThinking"
	case EventReading:
		return "EventReading"
	case EventBash:
		return "EventBash"
	case EventWriting:
		return "EventWriting"
	case EventSuccess:
		return "EventSuccess"
	case EventError:
		return "EventError"
	case EventIdle:
		return "EventIdle"
	case EventQuest:
		return "EventQuest"
	case EventCompact:
		return "EventCompact"
	case EventThinkHard:
		return "EventThinkHard"
	case EventSpawnAgent:
		return "EventSpawnAgent"
	case EventAgentComplete:
		return "EventAgentComplete"
	case EventTodoUpdate:
		return "EventTodoUpdate"
	case EventAskUser:
		return "EventAskUser"
	case EventEnemyHit:
		return "EventEnemyHit"
	case EventVictoryPose:
		return "EventVictoryPose"
	case EventGitPush:
		return "EventGitPush"
	case EventPlanStart:
		return "EventPlanStart"
	case EventPlanApproved:
		return "EventPlanApproved"
	case EventPermissionEscalation:
		return "EventPermissionEscalation"
	case EventTurnComplete:
		return "EventTurnComplete"
	case EventAllSessionsBusy:
		return "EventAllSessionsBusy"
	default:
		return "EventUnknown"
	}
}

// ─────────────────────────────────────────────────────────
// TestStatusSynthesizer_SessionCounts
//
// GUARANTEE: StatusSynthesizer.Update correctly counts active and busy sessions.
// Proof: Create 3 trackers; 2 in ClaudeWorking, 1 in Dormant. Call Update with
// EventBash. Assert ActiveSessions=2, BusySessions=2, Activity=ActivityRunning.
// ─────────────────────────────────────────────────────────
func TestStatusSynthesizer_SessionCounts(t *testing.T) {
	base := t.TempDir()

	// Create three trackers using real temp files.
	path1 := filepath.Join(base, "session1.jsonl")
	path2 := filepath.Join(base, "session2.jsonl")
	path3 := filepath.Join(base, "session3.jsonl")

	tracker1 := NewSessionTracker(path1)
	tracker2 := NewSessionTracker(path2)
	tracker3 := NewSessionTracker(path3)

	// Manually set states: two ClaudeWorking, one Dormant.
	// We are in package main (test file), so unexported fields are accessible.
	tracker1.state.Status = SessionClaudeWorking
	tracker2.state.Status = SessionClaudeWorking
	tracker3.state.Status = SessionDormant

	sessions := map[string]*SessionTracker{
		path1: tracker1,
		path2: tracker2,
		path3: tracker3,
	}

	synth := &StatusSynthesizer{}
	synth.Update(sessions, Event{Type: EventBash})

	snap := synth.Snapshot()

	if snap.ActiveSessions != 2 {
		t.Errorf("ActiveSessions = %d, want 2", snap.ActiveSessions)
	}
	if snap.BusySessions != 2 {
		t.Errorf("BusySessions = %d, want 2", snap.BusySessions)
	}
	if snap.Activity != ActivityRunning {
		t.Errorf("Activity = %v, want ActivityRunning", snap.Activity)
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_FiltersNoisyEvents
//
// GUARANTEE: NOISY_FILTERED — EventBash and EventReading are NOT forwarded to
// sm.Events; they are absorbed by the StatusSynthesizer. The synthesizer still
// reflects the latest activity (ActivityThinking for EventReading).
//
// Proof: Start SessionManager. Create a session file (init line + 100ms wait).
// Append an assistant Bash tool_use and an assistant Read tool_use. Wait 500ms
// and confirm no events appear on sm.Events. Confirm the snapshot activity is
// ActivityThinking (last event was EventReading).
// ─────────────────────────────────────────────────────────
func TestSessionManager_FiltersNoisyEvents(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-filter")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	target := filepath.Join(sub, "session.jsonl")

	// Phase 1: Create the file with a dummy init line to trigger tracker creation.
	writeJSONLFile(t, target, makeSystemMessage("init"))

	// Wait for fsnotify + handleFileChange to create the tracker.
	time.Sleep(100 * time.Millisecond)

	// Phase 2: Append a Bash tool_use (EventBash) and a Read tool_use (EventReading).
	appendJSONLFile(t, target,
		makeAssistantToolUse("Bash", "tu-noise-1", map[string]any{"command": "ls"}),
		makeAssistantToolUse("Read", "tu-noise-2", map[string]any{"file_path": "/tmp/foo"}),
	)

	// NOISY_FILTERED: neither EventBash nor EventReading should appear on sm.Events.
	events := drainEventsUntil(sm.Events, 500*time.Millisecond)
	for _, evt := range events {
		if evt.Type == EventBash {
			t.Errorf("NOISY_FILTERED: EventBash was forwarded to sm.Events — should be absorbed by StatusSynthesizer")
		}
		if evt.Type == EventReading {
			t.Errorf("NOISY_FILTERED: EventReading was forwarded to sm.Events — should be absorbed by StatusSynthesizer")
		}
	}

	// The synthesizer should reflect the last processed event (EventReading → ActivityThinking).
	snap := sm.Status.Snapshot()
	if snap.Activity != ActivityThinking {
		t.Errorf("NOISY_FILTERED: Status.Activity = %v, want ActivityThinking after EventReading", snap.Activity)
	}
}

// ─────────────────────────────────────────────────────────
// TestSessionManager_PassesActionableEvents
//
// GUARANTEE: ACTIONABLE_FORWARDED — stop_hook_summary (EventTurnComplete) IS
// forwarded to sm.Events because it is actionable.
//
// Proof: Start SessionManager. Create a session file (init line + 100ms wait).
// Append a system stop_hook_summary line. Assert EventTurnComplete appears on
// sm.Events within 3 seconds.
// ─────────────────────────────────────────────────────────
func TestSessionManager_PassesActionableEvents(t *testing.T) {
	base := t.TempDir()
	sub := makeSubdir(t, base, "project-actionable")

	sm := NewSessionManager(base)
	if err := sm.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer sm.Stop()

	time.Sleep(50 * time.Millisecond)

	target := filepath.Join(sub, "session.jsonl")

	// Phase 1: Create the file with a dummy init line to trigger tracker creation.
	writeJSONLFile(t, target, makeSystemMessage("init"))

	// Wait for fsnotify + handleFileChange to create the tracker.
	time.Sleep(100 * time.Millisecond)

	// Phase 2: Append a stop_hook_summary system message — this emits EventTurnComplete.
	appendJSONLFile(t, target, makeSystemMessage("stop_hook_summary"))

	// ACTIONABLE_FORWARDED: EventTurnComplete must appear on sm.Events.
	if !waitForEventType(sm.Events, EventTurnComplete, 3*time.Second) {
		t.Error("ACTIONABLE_FORWARDED: expected EventTurnComplete on sm.Events for stop_hook_summary, got nothing within timeout")
	}
}
