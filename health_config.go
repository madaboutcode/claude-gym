package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// configDirOverride is set by tests to use temp dirs instead of os.UserConfigDir().
var configDirOverride string

// HealthConfig holds user health preferences, loaded from os.UserConfigDir()/claude-gym/config.json
type HealthConfig struct {
	Profile                     string `json:"profile"`
	MicrobreakIntervalMinutes   int    `json:"microbreak_interval_minutes"`
	FullExerciseIntervalMinutes int    `json:"full_exercise_interval_minutes"`
	ClaudeBusyThresholdSeconds  int    `json:"claude_busy_threshold_seconds"`
	MaxSittingMinutes           int    `json:"max_sitting_minutes"`
	CooldownAfterDismissMinutes int    `json:"cooldown_after_dismiss_minutes"`
	SoundEnabled                bool   `json:"sound_enabled"`
	NotificationsEnabled        bool   `json:"notifications_enabled"`
}

// DefaultHealthConfig returns HealthConfig with sensible defaults.
func DefaultHealthConfig() HealthConfig {
	return HealthConfig{
		Profile:                     "gentle",
		MicrobreakIntervalMinutes:   20,
		FullExerciseIntervalMinutes: 60,
		ClaudeBusyThresholdSeconds:  120,
		MaxSittingMinutes:           90,
		CooldownAfterDismissMinutes: 5,
		SoundEnabled:                true,
		NotificationsEnabled:        true,
	}
}

// MicrobreakInterval returns the microbreak interval as a time.Duration.
func (c *HealthConfig) MicrobreakInterval() time.Duration {
	return time.Duration(c.MicrobreakIntervalMinutes) * time.Minute
}

// FullExerciseInterval returns the full exercise interval as a time.Duration.
func (c *HealthConfig) FullExerciseInterval() time.Duration {
	return time.Duration(c.FullExerciseIntervalMinutes) * time.Minute
}

// ClaudeBusyThreshold returns the Claude busy threshold as a time.Duration.
func (c *HealthConfig) ClaudeBusyThreshold() time.Duration {
	return time.Duration(c.ClaudeBusyThresholdSeconds) * time.Second
}

// MaxSitting returns the max sitting duration as a time.Duration.
func (c *HealthConfig) MaxSitting() time.Duration {
	return time.Duration(c.MaxSittingMinutes) * time.Minute
}

// CooldownAfterDismiss returns the cooldown duration after dismissing a prompt.
func (c *HealthConfig) CooldownAfterDismiss() time.Duration {
	return time.Duration(c.CooldownAfterDismissMinutes) * time.Minute
}

// configPath returns the platform-specific path to the health config file.
func configPath() (string, error) {
	var base string
	if configDirOverride != "" {
		base = configDirOverride
	} else {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "claude-gym", "config.json"), nil
}

// LoadHealthConfig loads HealthConfig from disk, creating the file with defaults if absent.
// It never returns an error — on any failure it logs a warning and returns defaults.
func LoadHealthConfig() (*HealthConfig, error) {
	// Start with defaults so unmarshaling over them preserves missing fields.
	cfg := DefaultHealthConfig()

	path, err := configPath()
	if err != nil {
		slog.Warn("health_config: cannot determine config dir", "error", err)
		return &cfg, nil
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// First run: create the config directory and write defaults.
		dir := filepath.Dir(path)
		if mkErr := os.MkdirAll(dir, 0755); mkErr != nil {
			slog.Warn("health_config: cannot create config dir", "error", mkErr)
			return &cfg, nil
		}
		defaultData, _ := json.MarshalIndent(cfg, "", "  ")
		if writeErr := os.WriteFile(path, defaultData, 0644); writeErr != nil {
			slog.Warn("health_config: cannot write default config", "error", writeErr)
		}
		return &cfg, nil
	}
	if err != nil {
		slog.Warn("health_config: cannot read config", "error", err)
		return &cfg, nil
	}

	// Unmarshal over defaults — fields absent from JSON keep their default values.
	if jsonErr := json.Unmarshal(data, &cfg); jsonErr != nil {
		slog.Warn("health_config: invalid JSON, using defaults", "error", jsonErr)
		cfg = DefaultHealthConfig()
		return &cfg, nil
	}

	// Guard against zero-value intervals (invalid — would trigger immediately).
	// This happens when Save() serializes a partially-initialized struct.
	cfg.applyDefaults()

	return &cfg, nil
}

// applyDefaults fills in zero-value numeric fields with sensible defaults.
// Zero is never a valid interval — it causes immediate triggers. This guards
// against corrupted configs (e.g. Save() serializing a partially-initialized struct).
func (c *HealthConfig) applyDefaults() {
	defaults := DefaultHealthConfig()
	if c.MicrobreakIntervalMinutes <= 0 {
		c.MicrobreakIntervalMinutes = defaults.MicrobreakIntervalMinutes
	}
	if c.FullExerciseIntervalMinutes <= 0 {
		c.FullExerciseIntervalMinutes = defaults.FullExerciseIntervalMinutes
	}
	if c.ClaudeBusyThresholdSeconds <= 0 {
		c.ClaudeBusyThresholdSeconds = defaults.ClaudeBusyThresholdSeconds
	}
	if c.MaxSittingMinutes <= 0 {
		c.MaxSittingMinutes = defaults.MaxSittingMinutes
	}
	if c.CooldownAfterDismissMinutes <= 0 {
		c.CooldownAfterDismissMinutes = defaults.CooldownAfterDismissMinutes
	}
}

// Save writes the current config to disk at the same path LoadHealthConfig reads from.
// It creates the config directory if it does not already exist.
func (c *HealthConfig) Save() error {
	path, err := configPath()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if mkErr := os.MkdirAll(dir, 0755); mkErr != nil {
		return mkErr
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// Reload re-reads the config file from disk and updates the receiver in place.
func (c *HealthConfig) Reload() error {
	reloaded, err := LoadHealthConfig()
	if err != nil {
		return err
	}
	*c = *reloaded
	return nil
}
