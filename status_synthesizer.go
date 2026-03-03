package main

import (
	"sync"
	"time"
)

// ClaudeActivity represents what Claude is doing across all sessions.
type ClaudeActivity int

const (
	ActivityIdle     ClaudeActivity = iota // no active sessions or all waiting
	ActivityThinking                       // reading/thinking/planning
	ActivityCoding                         // writing/editing files
	ActivityRunning                        // bash/commands executing
	ActivityWaiting                        // waiting for user input
)

// ClaudeStatus is a snapshot of overall multi-session state.
// Written by SessionManager.run() goroutine, read by game loop main thread.
type ClaudeStatus struct {
	Activity       ClaudeActivity
	ActiveSessions int // non-dormant sessions
	BusySessions   int // sessions in ClaudeWorking state
	UpdatedAt      time.Time
}

// StatusSynthesizer aggregates per-session state into a ClaudeStatus snapshot.
// Thread safety: writes happen in SessionManager.run(), reads from game loop.
type StatusSynthesizer struct {
	mu     sync.RWMutex
	status ClaudeStatus
}

// Snapshot returns a copy of the current status. Safe to call from any goroutine.
func (s *StatusSynthesizer) Snapshot() ClaudeStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status
}

// Update recomputes ClaudeStatus from the current session map and the most
// recent event. Called only from SessionManager.run() goroutine.
func (s *StatusSynthesizer) Update(sessions map[string]*SessionTracker, latestEvent Event) {
	active, busy := 0, 0
	for _, tracker := range sessions {
		if tracker.State() == SessionDormant {
			continue
		}
		active++
		if tracker.State() == SessionClaudeWorking {
			busy++
		}
	}

	s.mu.Lock()
	s.status = ClaudeStatus{
		Activity:       activityFromEvent(latestEvent.Type),
		ActiveSessions: active,
		BusySessions:   busy,
		UpdatedAt:      time.Now(),
	}
	s.mu.Unlock()
}

// activityFromEvent maps an event type to a ClaudeActivity for animation hints.
func activityFromEvent(t EventType) ClaudeActivity {
	switch t {
	case EventWriting:
		return ActivityCoding
	case EventBash:
		return ActivityRunning
	case EventThinking, EventReading, EventPlanStart, EventThinkHard, EventSpawnAgent:
		return ActivityThinking
	case EventAskUser, EventTurnComplete, EventPermissionEscalation:
		return ActivityWaiting
	default:
		return ActivityIdle
	}
}

// actionableEventTypes is the set of event types the game loop needs to act on
// immediately. All other events are absorbed by the StatusSynthesizer and not
// forwarded through the channel.
var actionableEventTypes = map[EventType]bool{
	EventAllSessionsBusy:      true,
	EventTurnComplete:         true,
	EventAskUser:              true,
	EventPermissionEscalation: true,
	EventSuccess:              true,
	EventError:                true,
	EventPlanApproved:         true,
	EventQuest:                true,
}
