package main

import (
	"log/slog"
	"os"
	"time"
)

// SessionManager coordinates all active Claude Code sessions and emits the
// aggregate trigger when every non-dormant session has Claude working.
type SessionManager struct {
	Events      chan Event
	dirWatcher  *DirWatcher
	sessions    map[string]*SessionTracker // filePath → tracker
	startTime   time.Time                  // only track files modified after this
	lastAllBusy bool                       // for edge-triggered aggregate
	baseDir     string                     // the watched directory
	done        chan struct{}
}

// NewSessionManager creates a SessionManager that watches baseDir.
// Call Start() to begin watching.
func NewSessionManager(baseDir string) *SessionManager {
	return &SessionManager{
		Events:    make(chan Event, 100),
		sessions:  make(map[string]*SessionTracker),
		startTime: time.Now(),
		baseDir:   baseDir,
		done:      make(chan struct{}),
	}
}

// Start begins watching baseDir via DirWatcher and launches the processing goroutine.
// Returns an error if DirWatcher fails to start.
func (sm *SessionManager) Start() error {
	sm.dirWatcher = NewDirWatcher(sm.baseDir)
	if err := sm.dirWatcher.Start(); err != nil {
		return err
	}

	go sm.run()
	return nil
}

// Stop signals the processing goroutine to exit and stops the DirWatcher.
func (sm *SessionManager) Stop() {
	select {
	case <-sm.done:
		// already closed
	default:
		close(sm.done)
	}
}

// run is the main processing goroutine. It reads file paths from DirWatcher,
// processes changes, and evaluates the aggregate trigger after each update.
func (sm *SessionManager) run() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	defer sm.dirWatcher.Stop()

	for {
		select {
		case <-sm.done:
			return

		case filePath, ok := <-sm.dirWatcher.Changes:
			if !ok {
				// DirWatcher channel closed — DirWatcher stopped.
				return
			}
			sm.handleFileChange(filePath)

		case now := <-ticker.C:
			sm.runDormancySweep(now)
		}
	}
}

// handleFileChange processes a file change notification from DirWatcher.
func (sm *SessionManager) handleFileChange(filePath string) {
	// POST_START_ONLY: skip files that were last modified before startTime.
	info, err := os.Stat(filePath)
	if err != nil {
		// File may have been deleted or is otherwise inaccessible — skip.
		slog.Warn("session_manager: stat failed for changed file", "path", filePath, "err", err)
		return
	}
	if info.ModTime().Before(sm.startTime) {
		return
	}

	// Create a SessionTracker for new files.
	tracker, exists := sm.sessions[filePath]
	if !exists {
		tracker = NewSessionTracker(filePath)
		sm.sessions[filePath] = tracker
	}

	// Process new lines and forward events.
	events, err := tracker.ProcessChanges()
	if err != nil {
		slog.Warn("session_manager: ProcessChanges failed", "path", filePath, "err", err)
		return
	}
	for _, evt := range events {
		select {
		case sm.Events <- evt:
		default:
			slog.Warn("session_manager: Events channel full, dropping event", "type", evt.Type)
		}
	}

	// Evaluate aggregate trigger after state may have changed.
	sm.evaluateAggregate()
}

// runDormancySweep calls CheckDormancy on all tracked sessions.
func (sm *SessionManager) runDormancySweep(now time.Time) {
	for _, tracker := range sm.sessions {
		tracker.CheckDormancy(now)
	}
	// Re-evaluate after dormancy state may have changed.
	sm.evaluateAggregate()
}

// evaluateAggregate checks whether ALL non-dormant sessions are in ClaudeWorking
// state and emits EventAllSessionsBusy on a false→true edge transition.
//
// Conditions for emitting:
//
//	(a) at least 1 non-dormant session exists
//	(b) ALL non-dormant sessions are ClaudeWorking
//	(c) lastAllBusy was false (edge-triggered)
func (sm *SessionManager) evaluateAggregate() {
	nonDormantCount := 0
	allWorking := true

	for _, tracker := range sm.sessions {
		status := tracker.State()
		if status == SessionDormant {
			continue // dormant sessions don't affect the aggregate
		}
		nonDormantCount++
		if status != SessionClaudeWorking {
			allWorking = false
		}
	}

	currentAllBusy := nonDormantCount > 0 && allWorking

	// Edge-triggered: emit only on false → true transition.
	if currentAllBusy && !sm.lastAllBusy {
		select {
		case sm.Events <- Event{Type: EventAllSessionsBusy, Details: "All sessions busy"}:
		default:
			slog.Warn("session_manager: Events channel full, dropping EventAllSessionsBusy")
		}
	}

	sm.lastAllBusy = currentAllBusy
}
