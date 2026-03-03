package main

import (
	"errors"
	"testing"
)

// notifyRecorder captures calls to notifyFunc for test assertions.
type notifyRecorder struct {
	calls []notifyCall
}

type notifyCall struct {
	title   string
	message string
}

func (r *notifyRecorder) record(title, message string, icon any) error {
	r.calls = append(r.calls, notifyCall{title: title, message: message})
	return nil
}

func (r *notifyRecorder) callCount() int { return len(r.calls) }

// installRecorders replaces notifyFunc and alertFunc with recording stubs and
// returns a cleanup function that restores the originals.
func installRecorders(notifyRec, alertRec *notifyRecorder) func() {
	origNotify := notifyFunc
	origAlert := alertFunc
	notifyFunc = notifyRec.record
	alertFunc = alertRec.record
	return func() {
		notifyFunc = origNotify
		alertFunc = origAlert
	}
}

func TestNotifier_DisabledNoop(t *testing.T) {
	notifyRec := &notifyRecorder{}
	alertRec := &notifyRecorder{}
	restore := installRecorders(notifyRec, alertRec)
	defer restore()

	cfg := &HealthConfig{
		NotificationsEnabled: false,
		SoundEnabled:         true,
	}
	n := NewNotifier(cfg)

	if err := n.NotifyBreak("Test", "Should be no-op"); err != nil {
		t.Errorf("NOTIFICATIONS_DISABLED_NOOP: NotifyBreak should return nil when disabled, got %v", err)
	}
	if err := n.AlertBreak("Test", "Should be no-op"); err != nil {
		t.Errorf("NOTIFICATIONS_DISABLED_NOOP: AlertBreak should return nil when disabled, got %v", err)
	}

	if notifyRec.callCount() != 0 {
		t.Errorf("NOTIFICATIONS_DISABLED_NOOP: notifyFunc should not be called when disabled, got %d calls", notifyRec.callCount())
	}
	if alertRec.callCount() != 0 {
		t.Errorf("NOTIFICATIONS_DISABLED_NOOP: alertFunc should not be called when disabled, got %d calls", alertRec.callCount())
	}
}

func TestNotifier_SoundDisabled_DowngradesToNotify(t *testing.T) {
	notifyRec := &notifyRecorder{}
	alertRec := &notifyRecorder{}
	restore := installRecorders(notifyRec, alertRec)
	defer restore()

	cfg := &HealthConfig{
		NotificationsEnabled: true,
		SoundEnabled:         false,
	}
	n := NewNotifier(cfg)

	if err := n.AlertBreak("Break time", "Stand up!"); err != nil {
		t.Errorf("SOUND_DISABLED_DOWNGRADES: AlertBreak should succeed, got %v", err)
	}

	// Sound is disabled: alertFunc must NOT be called; notifyFunc must be called instead.
	if alertRec.callCount() != 0 {
		t.Errorf("SOUND_DISABLED_DOWNGRADES: alertFunc must not be called when sound is disabled, got %d calls", alertRec.callCount())
	}
	if notifyRec.callCount() != 1 {
		t.Errorf("SOUND_DISABLED_DOWNGRADES: notifyFunc should be called once as fallback, got %d calls", notifyRec.callCount())
	}
}

func TestNotifier_NotifyBreak_CallsBeeep(t *testing.T) {
	notifyRec := &notifyRecorder{}
	alertRec := &notifyRecorder{}
	restore := installRecorders(notifyRec, alertRec)
	defer restore()

	cfg := &HealthConfig{
		NotificationsEnabled: true,
		SoundEnabled:         true,
	}
	n := NewNotifier(cfg)

	if err := n.NotifyBreak("Take a break", "Stretch!"); err != nil {
		t.Errorf("NOTIFY_BREAK_CALLS_BEEEP: expected nil error, got %v", err)
	}

	if notifyRec.callCount() != 1 {
		t.Errorf("NOTIFY_BREAK_CALLS_BEEEP: expected 1 call to notifyFunc, got %d", notifyRec.callCount())
	}
	call := notifyRec.calls[0]
	if call.title != "Take a break" {
		t.Errorf("NOTIFY_BREAK_CALLS_BEEEP: expected title 'Take a break', got %q", call.title)
	}
	if call.message != "Stretch!" {
		t.Errorf("NOTIFY_BREAK_CALLS_BEEEP: expected message 'Stretch!', got %q", call.message)
	}
}

func TestNotifier_AlertBreak_CallsBeeepAlert(t *testing.T) {
	notifyRec := &notifyRecorder{}
	alertRec := &notifyRecorder{}
	restore := installRecorders(notifyRec, alertRec)
	defer restore()

	cfg := &HealthConfig{
		NotificationsEnabled: true,
		SoundEnabled:         true,
	}
	n := NewNotifier(cfg)

	if err := n.AlertBreak("Exercise time", "Do 10 squats!"); err != nil {
		t.Errorf("ALERT_BREAK_CALLS_BEEEP_ALERT: expected nil error, got %v", err)
	}

	if alertRec.callCount() != 1 {
		t.Errorf("ALERT_BREAK_CALLS_BEEEP_ALERT: expected 1 call to alertFunc, got %d", alertRec.callCount())
	}
	if notifyRec.callCount() != 0 {
		t.Errorf("ALERT_BREAK_CALLS_BEEEP_ALERT: notifyFunc should not be called when sound is enabled, got %d calls", notifyRec.callCount())
	}
}

func TestNotifier_NotifyBreak_PropagatesError(t *testing.T) {
	origNotify := notifyFunc
	origAlert := alertFunc
	defer func() {
		notifyFunc = origNotify
		alertFunc = origAlert
	}()

	sentinelErr := errors.New("notification daemon not running")
	notifyFunc = func(title, message string, icon any) error {
		return sentinelErr
	}
	alertFunc = func(title, message string, icon any) error { return nil }

	cfg := &HealthConfig{
		NotificationsEnabled: true,
		SoundEnabled:         true,
	}
	n := NewNotifier(cfg)

	err := n.NotifyBreak("Fail", "This should fail")
	if !errors.Is(err, sentinelErr) {
		t.Errorf("NOTIFY_BREAK_PROPAGATES_ERROR: expected sentinel error, got %v", err)
	}
}

func TestNotifier_AlertBreak_PropagatesError(t *testing.T) {
	origNotify := notifyFunc
	origAlert := alertFunc
	defer func() {
		notifyFunc = origNotify
		alertFunc = origAlert
	}()

	sentinelErr := errors.New("alert daemon not running")
	notifyFunc = func(title, message string, icon any) error { return nil }
	alertFunc = func(title, message string, icon any) error {
		return sentinelErr
	}

	cfg := &HealthConfig{
		NotificationsEnabled: true,
		SoundEnabled:         true,
	}
	n := NewNotifier(cfg)

	err := n.AlertBreak("Fail", "This should fail")
	if !errors.Is(err, sentinelErr) {
		t.Errorf("ALERT_BREAK_PROPAGATES_ERROR: expected sentinel error, got %v", err)
	}
}

func TestNotifier_ConfigPointer_ReflectsReload(t *testing.T) {
	notifyRec := &notifyRecorder{}
	alertRec := &notifyRecorder{}
	restore := installRecorders(notifyRec, alertRec)
	defer restore()

	cfg := &HealthConfig{
		NotificationsEnabled: false,
		SoundEnabled:         false,
	}
	n := NewNotifier(cfg)

	// Initially disabled — no calls expected.
	_ = n.NotifyBreak("Test", "msg")
	if notifyRec.callCount() != 0 {
		t.Fatal("CONFIG_POINTER_REFLECTS_RELOAD: expected 0 notify calls while disabled")
	}

	// Mutate config in place (simulating Reload).
	cfg.NotificationsEnabled = true
	cfg.SoundEnabled = true

	_ = n.NotifyBreak("Test", "msg")
	if notifyRec.callCount() != 1 {
		t.Errorf("CONFIG_POINTER_REFLECTS_RELOAD: expected 1 notify call after enabling, got %d", notifyRec.callCount())
	}
}
