package main

import (
	"time"
)

// IdleDetector reports how long since the user's last keyboard/mouse input.
type IdleDetector interface {
	// IdleDuration returns time since last input and whether the value is reliable.
	// When not available, returns (0, false).
	IdleDuration() (time.Duration, bool)
	// Available returns true if platform idle detection is supported.
	Available() bool
}

// stubIdleDetector is a fallback when no platform idle detection is available.
type stubIdleDetector struct{}

func (s *stubIdleDetector) IdleDuration() (time.Duration, bool) {
	return 0, false
}

func (s *stubIdleDetector) Available() bool {
	return false
}

// NewIdleDetector returns a platform-appropriate IdleDetector.
// Falls back to a stub if platform detection is unavailable.
func NewIdleDetector() IdleDetector {
	// For now, always return stub. Platform implementation can be added later
	// when github.com/lextoumbourou/idle is integrated.
	return &stubIdleDetector{}
}
