package main

import (
	"testing"
	"time"
)

func defaultTestConfig() HealthConfig {
	return HealthConfig{
		Profile:                     "gentle",
		MicrobreakIntervalMinutes:   20,
		FullExerciseIntervalMinutes: 60,
		ClaudeBusyThresholdSeconds:  120, // 2 minutes
		MaxSittingMinutes:           90,
		CooldownAfterDismissMinutes: 5,
		SoundEnabled:                true,
		NotificationsEnabled:        true,
	}
}

func TestScheduler_BreakInProgressBlocks(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		BreakInProgress: true,
		WorkingDuration: 30 * time.Minute,
		AllSessionsBusy: true,
		BusyDuration:    3 * time.Minute,
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakNone {
		t.Errorf("expected BreakNone when break in progress, got %v", decision.Type)
	}
}

func TestScheduler_NotBusyBlocks(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		AllSessionsBusy: false,
		WorkingDuration: 30 * time.Minute,
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakNone {
		t.Errorf("expected BreakNone when not all sessions busy, got %v", decision.Type)
	}
}

func TestScheduler_MicrobreakTriggers(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		WorkingDuration: 21 * time.Minute,
		BusyDuration:    3 * time.Minute,
		AllSessionsBusy: true,
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakMicrobreak {
		t.Errorf("expected BreakMicrobreak for 21 min working, got %v", decision.Type)
	}
}

func TestScheduler_FullTriggers(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		WorkingDuration: 62 * time.Minute,
		BusyDuration:    3 * time.Minute,
		AllSessionsBusy: true,
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakFull {
		t.Errorf("expected BreakFull for 62 min working, got %v", decision.Type)
	}
}

func TestScheduler_StandUpOverridesCooldown(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		SittingDuration: 92 * time.Minute,
		AllSessionsBusy: true,
		BusyDuration:    3 * time.Minute,
		LastDismissTime: now.Add(-2 * time.Minute), // 2 min ago, in 5 min cooldown
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakStandUp {
		t.Errorf("expected BreakStandUp to override cooldown, got %v", decision.Type)
	}
}

func TestScheduler_CooldownBlocksMicro(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		WorkingDuration: 25 * time.Minute,
		AllSessionsBusy: true,
		BusyDuration:    3 * time.Minute,
		LastDismissTime: now.Add(-2 * time.Minute), // 2 min ago, in 5 min cooldown
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakNone {
		t.Errorf("expected BreakNone due to cooldown, got %v", decision.Type)
	}
}

func TestScheduler_Priority(t *testing.T) {
	cfg := defaultTestConfig()
	now := time.Now()
	snapshot := ActivitySnapshot{
		SittingDuration: 92 * time.Minute,
		WorkingDuration: 62 * time.Minute,
		AllSessionsBusy: true,
		BusyDuration:    3 * time.Minute,
	}
	decision := EvaluateBreak(snapshot, cfg, now)
	if decision.Type != BreakStandUp {
		t.Errorf("expected BreakStandUp to take priority over BreakFull, got %v", decision.Type)
	}
}
