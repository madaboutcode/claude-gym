package main

import (
	"log/slog"

	"github.com/gen2brain/beeep"
)

// notifyFunc and alertFunc are package-level variables so tests can replace them
// without triggering real OS notifications.
var notifyFunc func(title, message string, icon any) error = beeep.Notify
var alertFunc func(title, message string, icon any) error = beeep.Alert

// Notifier sends system notifications for break prompts.
// Respects HealthConfig flags for notifications and sound.
type Notifier struct {
	cfg *HealthConfig
}

// NewNotifier creates a Notifier that reads config from the provided pointer.
// Config changes (via Reload) are reflected immediately since we hold a pointer.
func NewNotifier(cfg *HealthConfig) *Notifier {
	return &Notifier{cfg: cfg}
}

// NotifyBreak sends a silent system notification.
// No-op when notifications are disabled.
func (n *Notifier) NotifyBreak(title, message string) error {
	if !n.cfg.NotificationsEnabled {
		return nil
	}
	if err := notifyFunc(title, message, ""); err != nil {
		slog.Warn("notifier: notification failed", "error", err)
		return err
	}
	return nil
}

// AlertBreak sends a notification with sound.
// Falls back to silent notification when sound is disabled.
// No-op when notifications are disabled entirely.
func (n *Notifier) AlertBreak(title, message string) error {
	if !n.cfg.NotificationsEnabled {
		return nil
	}
	if !n.cfg.SoundEnabled {
		// Sound disabled — downgrade to silent notification
		return n.NotifyBreak(title, message)
	}
	if err := alertFunc(title, message, ""); err != nil {
		slog.Warn("notifier: alert failed", "error", err)
		return err
	}
	return nil
}
