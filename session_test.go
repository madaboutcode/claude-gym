package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// ─────────────────────────────────────────────────────────
// DeltaReader tests
// ─────────────────────────────────────────────────────────

// TestDeltaReader_ReadNew — append lines to a temp file, ReadNew() returns them.
// Proves: new lines are returned, successive calls advance the position.
func TestDeltaReader_ReadNew(t *testing.T) {
	path := createTempJSONL(t) // empty file

	dr := NewDeltaReader(path)

	// Nothing written yet — should return nothing.
	lines, err := dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected 0 lines on empty file, got %d", len(lines))
	}

	// Append two complete lines.
	appendToFile(t, path, `{"type":"system"}`)
	appendToFile(t, path, `{"type":"user"}`)

	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %v", len(lines), lines)
	}
	if lines[0] != `{"type":"system"}` {
		t.Errorf("line[0] = %q, want %q", lines[0], `{"type":"system"}`)
	}
	if lines[1] != `{"type":"user"}` {
		t.Errorf("line[1] = %q, want %q", lines[1], `{"type":"user"}`)
	}

	// Second call should return nothing (no new data).
	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error on second call: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected 0 lines on second call, got %d", len(lines))
	}

	// NO_HELD_FDS: verify the file can be opened freely after ReadNew() returns.
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("file should be openable after ReadNew() (NO_HELD_FDS): %v", err)
	}
	f.Close()
}

// TestDeltaReader_PartialLine — write an incomplete line, ReadNew() returns nothing;
// complete it with the rest + \n, ReadNew() returns the full line.
// Proves: COMPLETE_LINES guarantee — only \n-terminated lines are returned.
func TestDeltaReader_PartialLine(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/partial.jsonl"

	// Create an empty file.
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()

	dr := NewDeltaReader(path)

	// Write half a line (no trailing newline).
	f, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"type":"ass`) // incomplete JSON
	f.Close()

	// COMPLETE_LINES: half a line must NOT be returned.
	lines, err := dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected 0 lines for partial data, got %d: %v", len(lines), lines)
	}

	// Complete the line with the rest and a newline.
	f, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("istant\"}\n")
	f.Close()

	// Now ReadNew() should return the complete line.
	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// COMPLETE_LINES assertion
	if len(lines) != 1 {
		t.Fatalf("expected 1 complete line, got %d: %v", len(lines), lines)
	}
	want := `{"type":"assistant"}`
	if lines[0] != want {
		t.Errorf("got %q, want %q", lines[0], want)
	}
}

// TestDeltaReader_Truncation — write 100 bytes, read them, truncate to 0, write new
// content, ReadNew() returns new content (reads from beginning).
// Proves: TRUNCATION_RECOVERY guarantee.
func TestDeltaReader_Truncation(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/trunc.jsonl"

	// Write initial content.
	if err := os.WriteFile(path, []byte("{\"type\":\"old\"}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	dr := NewDeltaReader(path)

	// Read the initial line.
	lines, err := dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(lines) != 1 || lines[0] != `{"type":"old"}` {
		t.Fatalf("expected initial line, got %v", lines)
	}

	// Truncate the file to 0 and call ReadNew() — this is the truncation detection step.
	// After this, lastPos is 0 and partialBuf is cleared.
	if err := os.WriteFile(path, []byte{}, 0644); err != nil {
		t.Fatal(err)
	}

	// ReadNew() on the truncated file: detects size(0) < lastPos(>0), resets, returns nothing.
	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error on truncated file: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected 0 lines immediately after truncation, got %d", len(lines))
	}

	// Now write new content after the reset.
	newContent := "{\"type\":\"new_after_truncation\"}\n"
	if err := os.WriteFile(path, []byte(newContent), 0644); err != nil {
		t.Fatal(err)
	}

	// TRUNCATION_RECOVERY: lastPos was reset to 0, so new content is read from beginning.
	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error after truncation: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("expected 1 line after truncation recovery, got %d: %v", len(lines), lines)
	}
	if lines[0] != `{"type":"new_after_truncation"}` {
		t.Errorf("got %q, want %q", lines[0], `{"type":"new_after_truncation"}`)
	}
}

// TestDeltaReader_NoFile — ReadNew() on a nonexistent path returns (nil, nil).
func TestDeltaReader_NoFile(t *testing.T) {
	dr := NewDeltaReader("/tmp/this-file-does-not-exist-cgym-test.jsonl")

	lines, err := dr.ReadNew()
	if err != nil {
		t.Fatalf("expected nil error for missing file, got %v", err)
	}
	if lines != nil {
		t.Fatalf("expected nil slice for missing file, got %v", lines)
	}
}

// TestDeltaReader_BufferLimit — write >10MB without a newline, ReadNew() discards the
// buffer and resets position rather than growing unboundedly.
// Proves: BUFFER_SAFETY guarantee.
func TestDeltaReader_BufferLimit(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/big.jsonl"

	// Write 10MB + 1 byte without any newline.
	bigData := make([]byte, maxPartialBuf+1)
	for i := range bigData {
		bigData[i] = 'x'
	}
	if err := os.WriteFile(path, bigData, 0644); err != nil {
		t.Fatal(err)
	}

	dr := NewDeltaReader(path)

	// BUFFER_SAFETY: must not return an error, must return no lines, buffer cleared.
	lines, err := dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error on large buffer: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected 0 lines when buffer limit exceeded, got %d", len(lines))
	}

	// Internal buffer must be empty after the safety reset.
	if len(dr.partialBuf) != 0 {
		t.Errorf("expected partialBuf cleared after limit exceeded, got %d bytes", len(dr.partialBuf))
	}

	// Subsequent writes with a proper newline should work normally.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("{\"type\":\"after_reset\"}\n")
	f.Close()

	lines, err = dr.ReadNew()
	if err != nil {
		t.Fatalf("unexpected error after reset: %v", err)
	}
	if len(lines) != 1 || lines[0] != `{"type":"after_reset"}` {
		t.Fatalf("expected recovery line after buffer reset, got %v", lines)
	}
}

// ─────────────────────────────────────────────────────────
// SessionState tests
// ─────────────────────────────────────────────────────────

// TestSessionState_ClaudeWorking — EventThinking/EventReading/EventWriting/EventBash/
// EventSpawnAgent push status to ClaudeWorking.
// Proves: STATE_TRANSITIONS guarantee.
func TestSessionState_ClaudeWorking(t *testing.T) {
	triggers := []EventType{
		EventThinking,
		EventReading,
		EventWriting,
		EventBash,
		EventSpawnAgent,
		EventThinkHard,
		EventPlanStart,
	}

	for _, evt := range triggers {
		s := NewSessionState() // starts UserNeeded
		s.Transition(evt)
		// STATE_TRANSITIONS assertion
		if s.Status != SessionClaudeWorking {
			t.Errorf("event %v: expected SessionClaudeWorking, got %v", evt, s.Status)
		}
	}
}

// TestSessionState_UserNeeded — EventQuest/EventAskUser/EventTurnComplete/EventSuccess/
// EventError push status to UserNeeded.
func TestSessionState_UserNeeded(t *testing.T) {
	triggers := []EventType{
		EventQuest,
		EventAskUser,
		EventTurnComplete,
		EventSuccess,
		EventError,
		EventPlanApproved,
		EventPermissionEscalation,
	}

	for _, evt := range triggers {
		// Start from ClaudeWorking so we can observe the transition.
		s := NewSessionState()
		s.Status = SessionClaudeWorking

		s.Transition(evt)
		if s.Status != SessionUserNeeded {
			t.Errorf("event %v: expected SessionUserNeeded, got %v", evt, s.Status)
		}
	}
}

// TestSessionState_Dormancy — set LastEventTime 31 minutes ago, CheckDormancy → Dormant.
// Proves: DORMANCY guarantee.
func TestSessionState_Dormancy(t *testing.T) {
	s := NewSessionState()
	s.Status = SessionClaudeWorking
	s.LastEventTime = time.Now().Add(-31 * time.Minute)

	now := time.Now()
	s.CheckDormancy(now)

	// DORMANCY assertion
	if s.Status != SessionDormant {
		t.Errorf("expected SessionDormant after 31 min of inactivity, got %v", s.Status)
	}
}

// TestSessionState_WakeFromDormant — Dormant + EventThinking → ClaudeWorking.
// Proves: WAKE guarantee — Dormant is not a final state.
func TestSessionState_WakeFromDormant(t *testing.T) {
	s := NewSessionState()
	s.Status = SessionDormant
	s.LastEventTime = time.Now().Add(-60 * time.Minute)

	// WAKE assertion: any ClaudeWorking trigger wakes the dormant session.
	s.Transition(EventThinking)
	if s.Status != SessionClaudeWorking {
		t.Errorf("expected ClaudeWorking after waking from Dormant, got %v", s.Status)
	}
}

// TestSessionState_LastEventTime — every Transition() call updates LastEventTime,
// even for events that do not change the status.
// Proves: TIMESTAMP guarantee.
func TestSessionState_LastEventTime(t *testing.T) {
	s := NewSessionState()

	// All classified event types plus an unclassified one.
	allEvents := []EventType{
		EventThinking,
		EventReading,
		EventWriting,
		EventBash,
		EventSpawnAgent,
		EventThinkHard,
		EventPlanStart,
		EventQuest,
		EventAskUser,
		EventTurnComplete,
		EventSuccess,
		EventError,
		EventPlanApproved,
		EventPermissionEscalation,
		EventSystemInit, // unclassified — should still update timestamp
	}

	for _, evt := range allEvents {
		before := time.Now()
		s.Transition(evt)
		after := time.Now()

		// TIMESTAMP assertion: LastEventTime must be within [before, after].
		if s.LastEventTime.Before(before) || s.LastEventTime.After(after) {
			t.Errorf("event %v: LastEventTime %v not in expected range [%v, %v]",
				evt, s.LastEventTime, before, after)
		}
	}
}

// TestSessionState_CheckDormancy_NotDormantYet — 29 minutes is not enough.
func TestSessionState_CheckDormancy_NotDormantYet(t *testing.T) {
	s := NewSessionState()
	s.Status = SessionClaudeWorking
	s.LastEventTime = time.Now().Add(-29 * time.Minute)

	s.CheckDormancy(time.Now())

	if s.Status == SessionDormant {
		t.Error("expected session NOT to be dormant at 29 minutes")
	}
}

// ─────────────────────────────────────────────────────────
// Helpers — local to this file (no dependency on testutil_test.go helpers
// that operate on *Watcher)
// ─────────────────────────────────────────────────────────

// writeRaw writes bytes directly to a file without appending a newline.
func writeRaw(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatalf("writeRaw: open %s: %v", path, err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		t.Fatalf("writeRaw: write: %v", err)
	}
}

// sessionStatusName returns a human-readable name for a SessionStatus value.
func sessionStatusName(s SessionStatus) string {
	switch s {
	case SessionClaudeWorking:
		return "ClaudeWorking"
	case SessionUserNeeded:
		return "UserNeeded"
	case SessionDormant:
		return "Dormant"
	default:
		return "unknown"
	}
}

// ensure the helpers above are used (suppress unused-variable linter warnings).
var _ = writeRaw
var _ = sessionStatusName
var _ = strings.Contains
