package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// setConfigDir points LoadHealthConfig at a temp directory for the duration of the test.
func setConfigDir(t *testing.T, dir string) {
	t.Helper()
	original := configDirOverride
	configDirOverride = dir
	t.Cleanup(func() { configDirOverride = original })
}

// TestHealthConfig_MissingFile verifies that when no config file exists:
//   - LoadHealthConfig returns the default profile ("gentle")
//   - A config file is created at the expected path on disk
func TestHealthConfig_MissingFile(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if cfg.Profile != "gentle" {
		t.Errorf("profile: got %q, want %q", cfg.Profile, "gentle")
	}
	if cfg.MicrobreakIntervalMinutes != 20 {
		t.Errorf("microbreak_interval_minutes: got %d, want 20", cfg.MicrobreakIntervalMinutes)
	}

	// Verify the file was actually written to disk.
	expectedPath := filepath.Join(dir, "claude-gym", "config.json")
	if _, statErr := os.Stat(expectedPath); os.IsNotExist(statErr) {
		t.Errorf("expected config file to be created at %s, but it was not", expectedPath)
	}
}

// TestHealthConfig_PartialJSON verifies that a JSON file with only some fields set
// causes the remaining fields to be filled with their defaults.
func TestHealthConfig_PartialJSON(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	// Write a partial config — only profile is set.
	configDir := filepath.Join(dir, "claude-gym")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	partial := `{"profile":"active"}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(partial), 0644); err != nil {
		t.Fatalf("failed to write partial config: %v", err)
	}

	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	if cfg.Profile != "active" {
		t.Errorf("profile: got %q, want %q", cfg.Profile, "active")
	}
	// Missing field must be filled from defaults — this exercises the "unmarshal over defaults" path.
	if cfg.MicrobreakIntervalMinutes != 20 {
		t.Errorf("microbreak_interval_minutes: got %d, want 20 (default)", cfg.MicrobreakIntervalMinutes)
	}
	if cfg.FullExerciseIntervalMinutes != 60 {
		t.Errorf("full_exercise_interval_minutes: got %d, want 60 (default)", cfg.FullExerciseIntervalMinutes)
	}
	// Booleans absent from JSON must also keep their defaults (true).
	if !cfg.SoundEnabled {
		t.Error("sound_enabled: got false, want true (default)")
	}
	if !cfg.NotificationsEnabled {
		t.Error("notifications_enabled: got false, want true (default)")
	}
}

// TestHealthConfig_InvalidJSON verifies that corrupt JSON causes LoadHealthConfig to
// return defaults gracefully without panicking or returning an error.
func TestHealthConfig_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	configDir := filepath.Join(dir, "claude-gym")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(`{bad json`), 0644); err != nil {
		t.Fatalf("failed to write bad config: %v", err)
	}

	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("expected no error on invalid JSON (graceful degradation), got: %v", err)
	}

	defaults := DefaultHealthConfig()
	if cfg.Profile != defaults.Profile {
		t.Errorf("profile: got %q, want default %q", cfg.Profile, defaults.Profile)
	}
	if cfg.MicrobreakIntervalMinutes != defaults.MicrobreakIntervalMinutes {
		t.Errorf("microbreak_interval_minutes: got %d, want default %d",
			cfg.MicrobreakIntervalMinutes, defaults.MicrobreakIntervalMinutes)
	}
}

// TestHealthConfig_Reload verifies that Reload() picks up changes written to disk after
// the initial load — the core contract for hot-reloading user preferences.
func TestHealthConfig_Reload(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	configDir := filepath.Join(dir, "claude-gym")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	configFile := filepath.Join(configDir, "config.json")

	// Initial config: profile = "gentle"
	initial := map[string]interface{}{
		"profile":                       "gentle",
		"microbreak_interval_minutes":   20,
		"full_exercise_interval_minutes": 60,
		"claude_busy_threshold_seconds": 120,
		"max_sitting_minutes":           90,
		"cooldown_after_dismiss_minutes": 5,
		"sound_enabled":                 true,
		"notifications_enabled":         true,
	}
	writeJSON(t, configFile, initial)

	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}
	if cfg.Profile != "gentle" {
		t.Fatalf("initial profile: got %q, want %q", cfg.Profile, "gentle")
	}

	// Update config on disk: switch to "active" profile with different interval.
	updated := map[string]interface{}{
		"profile":                       "active",
		"microbreak_interval_minutes":   15,
		"full_exercise_interval_minutes": 45,
		"claude_busy_threshold_seconds": 60,
		"max_sitting_minutes":           60,
		"cooldown_after_dismiss_minutes": 3,
		"sound_enabled":                 false,
		"notifications_enabled":         true,
	}
	writeJSON(t, configFile, updated)

	if err := cfg.Reload(); err != nil {
		t.Fatalf("Reload() failed: %v", err)
	}

	if cfg.Profile != "active" {
		t.Errorf("after reload, profile: got %q, want %q", cfg.Profile, "active")
	}
	if cfg.MicrobreakIntervalMinutes != 15 {
		t.Errorf("after reload, microbreak_interval_minutes: got %d, want 15", cfg.MicrobreakIntervalMinutes)
	}
	if cfg.SoundEnabled {
		t.Error("after reload, sound_enabled: got true, want false")
	}
}

// TestHealthConfig_Save verifies that Save() persists the in-memory config to disk so
// that a subsequent Reload() picks up the saved values without reverting them.
// This is the core contract for profile selection from the tray menu.
func TestHealthConfig_Save(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	// Load defaults — creates the config file on disk with profile "gentle".
	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}
	if cfg.Profile != "gentle" {
		t.Fatalf("initial profile: got %q, want %q", cfg.Profile, "gentle")
	}

	// Mutate in memory and save — simulates what setProfile() does.
	cfg.Profile = "active"
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save() failed: %v", err)
	}

	// Reload from disk — must pick up "active", not revert to "gentle".
	if err := cfg.Reload(); err != nil {
		t.Fatalf("Reload() after Save() failed: %v", err)
	}
	if cfg.Profile != "active" {
		t.Errorf("after Save()+Reload(), profile: got %q, want %q", cfg.Profile, "active")
	}
}

// TestHealthConfig_ZeroValuesGetDefaults verifies that a config with explicit zero values
// (from a corrupted Save) gets defaults applied — 0 is never a valid interval.
// This is THE bug: setProfile saves only "profile" field, serializing zero values for
// all intervals. On reload, JSON 0 overwrites the defaults, causing MaxSitting=0
// and immediate break triggers.
func TestHealthConfig_ZeroValuesGetDefaults(t *testing.T) {
	dir := t.TempDir()
	setConfigDir(t, dir)

	configDir := filepath.Join(dir, "claude-gym")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}

	// This is the exact corrupted config from disk — all intervals are 0.
	corrupted := `{
		"profile": "active",
		"microbreak_interval_minutes": 0,
		"full_exercise_interval_minutes": 0,
		"claude_busy_threshold_seconds": 0,
		"max_sitting_minutes": 0,
		"cooldown_after_dismiss_minutes": 0,
		"sound_enabled": false,
		"notifications_enabled": false
	}`
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(corrupted), 0644); err != nil {
		t.Fatalf("failed to write corrupted config: %v", err)
	}

	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	defaults := DefaultHealthConfig()
	if cfg.MaxSittingMinutes != defaults.MaxSittingMinutes {
		t.Errorf("max_sitting_minutes: got %d, want %d (default)", cfg.MaxSittingMinutes, defaults.MaxSittingMinutes)
	}
	if cfg.MicrobreakIntervalMinutes != defaults.MicrobreakIntervalMinutes {
		t.Errorf("microbreak_interval_minutes: got %d, want %d (default)", cfg.MicrobreakIntervalMinutes, defaults.MicrobreakIntervalMinutes)
	}
	if cfg.ClaudeBusyThresholdSeconds != defaults.ClaudeBusyThresholdSeconds {
		t.Errorf("claude_busy_threshold_seconds: got %d, want %d (default)", cfg.ClaudeBusyThresholdSeconds, defaults.ClaudeBusyThresholdSeconds)
	}
	// Profile should be preserved — it's not an interval.
	if cfg.Profile != "active" {
		t.Errorf("profile: got %q, want %q", cfg.Profile, "active")
	}
}

// writeJSON marshals v as JSON and writes it to path.
func writeJSON(t *testing.T, path string, v interface{}) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("failed to marshal JSON: %v", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}
