package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxPartialBuf is the safety limit on the partial line buffer (10MB).
const maxPartialBuf = 10 * 1024 * 1024

// DeltaReader tracks incremental reads from a single file.
// It opens, reads, and closes the file on every ReadNew() call — no held fds.
type DeltaReader struct {
	filePath   string
	lastPos    int64
	partialBuf []byte // incomplete trailing line from previous read
}

// NewDeltaReader creates a DeltaReader for the given file path.
// Reading starts at position 0 — suitable for replay mode where you want all history.
func NewDeltaReader(filePath string) *DeltaReader {
	return &DeltaReader{filePath: filePath}
}

// NewDeltaReaderAtEnd creates a DeltaReader that starts at the current end of
// the file. Only lines written AFTER creation will be returned by ReadNew().
// If the file doesn't exist yet, behaves identically to NewDeltaReader.
func NewDeltaReaderAtEnd(filePath string) *DeltaReader {
	dr := &DeltaReader{filePath: filePath}
	if info, err := os.Stat(filePath); err == nil {
		dr.lastPos = info.Size()
	}
	slog.Debug("session: NewDeltaReaderAtEnd", "path", filepath.Base(filePath), "lastPos", dr.lastPos)
	return dr
}

// ReadNew opens the file, reads any bytes written since the last call, closes
// the file, and returns all complete (newline-terminated) lines.
//
// Guarantees:
//   - Only complete lines are returned (COMPLETE_LINES).
//   - Incomplete trailing data is buffered until the next call (COMPLETE_LINES).
//   - The file is closed before returning (NO_HELD_FDS).
//   - Truncation (file size < lastPos) resets reading to position 0 (TRUNCATION_RECOVERY).
//   - If partialBuf exceeds 10MB, it is discarded and lastPos reset (BUFFER_SAFETY).
//   - A missing file returns (nil, nil) — it may appear later.
func (d *DeltaReader) ReadNew() ([]string, error) {
	f, err := os.Open(d.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	fileSize := info.Size()

	// Detect truncation: file shrank since last read.
	if fileSize < d.lastPos {
		d.lastPos = 0
		d.partialBuf = nil
	}

	// Nothing new to read.
	if fileSize == d.lastPos {
		return nil, nil
	}

	// Seek to last read position.
	if _, err := f.Seek(d.lastPos, 0); err != nil {
		return nil, err
	}

	// Read new bytes. Use io.ReadFull to avoid short reads on large files.
	newBytes := make([]byte, fileSize-d.lastPos)
	n, err := io.ReadFull(f, newBytes)
	if err != nil {
		return nil, err
	}
	newBytes = newBytes[:n]

	// Advance position.
	d.lastPos += int64(n)
	slog.Debug("session: DeltaReader.ReadNew read new content", "path", filepath.Base(d.filePath), "bytesRead", n)

	// Prepend any previously buffered partial line.
	data := append(d.partialBuf, newBytes...)
	d.partialBuf = nil

	// Safety limit: if accumulated data exceeds 10MB without a newline, discard it.
	if len(data) > maxPartialBuf {
		d.partialBuf = nil
		d.lastPos = fileSize
		return nil, nil
	}

	// Split on newlines, buffer the incomplete trailing portion.
	var lines []string
	for {
		idx := strings.IndexByte(string(data), '\n')
		if idx < 0 {
			// No complete line — buffer the remainder.
			d.partialBuf = data
			break
		}
		line := string(data[:idx])
		lines = append(lines, line)
		data = data[idx+1:]
	}

	slog.Debug("session: DeltaReader.ReadNew produced lines", "path", filepath.Base(d.filePath), "lines", len(lines))
	return lines, nil
}

// ─────────────────────────────────────────────
// SessionState
// ─────────────────────────────────────────────

// SessionStatus represents which phase a Claude session is in.
type SessionStatus int

const (
	// SessionClaudeWorking means Claude is actively running tools, thinking, or writing.
	// The user is NOT needed at the keyboard.
	SessionClaudeWorking SessionStatus = iota

	// SessionUserNeeded means Claude finished a turn or is asking for input.
	// The user IS needed at the keyboard.
	SessionUserNeeded

	// SessionDormant means no events have arrived for 30+ minutes.
	// The session is invisible to the aggregate trigger.
	SessionDormant
)

// SessionState is a pure state machine for one Claude Code session.
// It has no I/O or goroutines — callers feed it events and time checks.
type SessionState struct {
	Status        SessionStatus
	LastEventTime time.Time
}

// NewSessionState creates a SessionState that starts in the UserNeeded state.
func NewSessionState() SessionState {
	return SessionState{
		Status:        SessionUserNeeded,
		LastEventTime: time.Now(),
	}
}

// claudeWorkingEvents is the set of event types that push a session into
// ClaudeWorking state (user NOT needed).
var claudeWorkingEvents = map[EventType]bool{
	EventThinking:    true,
	EventReading:     true,
	EventWriting:     true,
	EventBash:        true,
	EventSpawnAgent:  true,
	EventThinkHard:   true,
	EventPlanStart:   true,
}

// userNeededEvents is the set of event types that push a session into
// UserNeeded state (user IS needed).
var userNeededEvents = map[EventType]bool{
	EventQuest:                true,
	EventAskUser:              true,
	EventTurnComplete:         true,
	EventSuccess:              true,
	EventError:                true,
	EventPlanApproved:         true,
	EventPermissionEscalation: true,
}

// Transition updates the session state based on the incoming event type.
// LastEventTime is always updated regardless of whether the status changes.
func (s *SessionState) Transition(eventType EventType) {
	prev := s.Status
	s.LastEventTime = time.Now()

	if claudeWorkingEvents[eventType] {
		s.Status = SessionClaudeWorking
		if prev != s.Status {
			slog.Debug("session: state transition", "from", prev, "to", s.Status, "trigger", eventType)
		}
		return
	}
	if userNeededEvents[eventType] {
		s.Status = SessionUserNeeded
		if prev != s.Status {
			slog.Debug("session: state transition", "from", prev, "to", s.Status, "trigger", eventType)
		}
		return
	}
	// Unknown / unclassified event: update timestamp only, no state change.
}

// CheckDormancy sets the session to Dormant if no events have arrived in the
// last 30 minutes. It is a no-op if the session is already Dormant.
func (s *SessionState) CheckDormancy(now time.Time) {
	if now.Sub(s.LastEventTime) > 30*time.Minute {
		s.Status = SessionDormant
	}
}

// ─────────────────────────────────────────────
// SessionTracker
// ─────────────────────────────────────────────

// SessionTracker manages one JSONL file: incremental reading, JSONL parsing,
// and session state tracking. It composes DeltaReader, SessionParseState, and
// SessionState into a single per-file unit.
type SessionTracker struct {
	SessionParseState           // embedded — parseLine and friends work on this
	reader   *DeltaReader
	state    SessionState
	filePath string
}

// NewSessionTracker creates a SessionTracker for the given file path.
// The DeltaReader starts at EOF so only new lines are processed — live sessions
// don't replay their full history. SessionParseState is initialized with an
// empty ActiveTaskAgents map, and SessionState starts in UserNeeded.
func NewSessionTracker(filePath string) *SessionTracker {
	return &SessionTracker{
		SessionParseState: SessionParseState{
			ActiveTaskAgents: make(map[string]string),
		},
		reader:   NewDeltaReaderAtEnd(filePath),
		state:    NewSessionState(),
		filePath: filePath,
	}
}

// ProcessChanges reads any new complete lines from the file, parses them into
// Events, updates the session state machine for each event, and returns all
// events produced. Returns (nil, nil) when there are no new complete lines.
func (t *SessionTracker) ProcessChanges() ([]Event, error) {
	lines, err := t.reader.ReadNew()
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, nil
	}

	var all []Event
	for _, line := range lines {
		evts := t.parseLine(line)
		for _, evt := range evts {
			t.state.Transition(evt.Type)
			all = append(all, evt)
		}
	}
	return all, nil
}

// State returns the current SessionStatus of this session.
func (t *SessionTracker) State() SessionStatus {
	return t.state.Status
}

// CheckDormancy delegates the dormancy check to the underlying SessionState.
func (t *SessionTracker) CheckDormancy(now time.Time) {
	t.state.CheckDormancy(now)
}
