package main

import (
	"testing"
)

func testExercises() []ExerciseConfig {
	return []ExerciseConfig{
		{Name: "Neck Stretch", Category: "posture-reset", Intensity: "gentle", IsMicrobreak: true, DurationSeconds: 30},
		{Name: "Quick Neck Roll", Category: "posture-reset", Intensity: "gentle", IsMicrobreak: true, DurationSeconds: 30},
		{Name: "Hip Flexor Stretch", Category: "hip-opener", Intensity: "gentle", IsMicrobreak: true, DurationSeconds: 45},
		{Name: "Standing March", Category: "stand-up", Intensity: "moderate", IsMicrobreak: false, DurationSeconds: 30},
		{Name: "Stand Up & Stretch", Category: "stand-up", Intensity: "gentle", IsMicrobreak: true, DurationSeconds: 60},
		{Name: "Chair Dips", Category: "energy", Intensity: "moderate", IsMicrobreak: false, DurationSeconds: 45},
		{Name: "Spinal Twist", Category: "back-relief", Intensity: "gentle", IsMicrobreak: false, DurationSeconds: 45},
		{Name: "Squats", Category: "hip-opener", Intensity: "active", IsMicrobreak: false, DurationSeconds: 45},
	}
}

// TestPicker_MicrobreakFilter verifies that BreakMicrobreak only returns exercises
// where IsMicrobreak==true.
func TestPicker_MicrobreakFilter(t *testing.T) {
	p := NewExercisePicker(testExercises())
	result := p.Pick(BreakMicrobreak, "gentle")
	if !result.IsMicrobreak {
		t.Errorf("expected IsMicrobreak==true for BreakMicrobreak, got exercise %q with IsMicrobreak=false", result.Name)
	}
}

// TestPicker_StandUpCategory verifies that BreakStandUp only returns exercises
// in the "stand-up" category.
func TestPicker_StandUpCategory(t *testing.T) {
	p := NewExercisePicker(testExercises())
	result := p.Pick(BreakStandUp, "gentle")
	if result.Category != "stand-up" {
		t.Errorf("expected Category==\"stand-up\" for BreakStandUp, got %q", result.Category)
	}
}

// TestPicker_GentleProfile verifies that the "gentle" profile only returns exercises
// with Intensity=="gentle", across multiple picks.
func TestPicker_GentleProfile(t *testing.T) {
	p := NewExercisePicker(testExercises())
	for i := 0; i < 20; i++ {
		result := p.Pick(BreakFull, "gentle")
		if result.Intensity != "gentle" {
			t.Errorf("pick %d: expected Intensity==\"gentle\", got %q (exercise: %q)", i, result.Intensity, result.Name)
		}
	}
}

// TestPicker_AvoidsRecent verifies that Pick does not return the same exercise
// two picks in a row (no immediate repeat).
func TestPicker_AvoidsRecent(t *testing.T) {
	p := NewExercisePicker(testExercises())
	prev := p.Pick(BreakMicrobreak, "gentle")
	for i := 0; i < 5; i++ {
		next := p.Pick(BreakMicrobreak, "gentle")
		if next.Name == prev.Name {
			t.Errorf("pick %d: got immediate repeat of %q", i+1, prev.Name)
		}
		prev = next
	}
}

// TestPicker_FallbackOnEmpty verifies that Pick with an empty exercise list returns
// the hardcoded fallback exercise and does not panic.
func TestPicker_FallbackOnEmpty(t *testing.T) {
	p := NewExercisePicker([]ExerciseConfig{})
	result := p.Pick(BreakFull, "gentle")
	if result.Name == "" {
		t.Error("expected non-empty fallback exercise, got zero-value ExerciseConfig")
	}
	if result.Name != fallbackExercise.Name {
		t.Errorf("expected fallback exercise %q, got %q", fallbackExercise.Name, result.Name)
	}
}
