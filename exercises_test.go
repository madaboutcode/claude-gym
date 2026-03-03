package main

import (
	"encoding/json"
	"os"
	"testing"
)

// TestExerciseConfig_BackwardCompat verifies that old-format exercises (no new fields)
// get sensible defaults applied after loading. This is the backward-compat contract.
func TestExerciseConfig_BackwardCompat(t *testing.T) {
	oldFormat := []map[string]interface{}{
		{"name": "Chair Dips", "anim_row": 3, "reps": "10 reps"},
	}
	data, err := json.Marshal(oldFormat)
	if err != nil {
		t.Fatalf("failed to marshal test data: %v", err)
	}

	tmp, err := os.CreateTemp(t.TempDir(), "exercises-*.json")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	if _, err := tmp.Write(data); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	tmp.Close()

	exercises, err := LoadExercises(tmp.Name())
	if err != nil {
		t.Fatalf("LoadExercises failed: %v", err)
	}

	e := exercises[0]
	if e.Category != "energy" {
		t.Errorf("expected default category %q, got %q", "energy", e.Category)
	}
	if e.Intensity != "moderate" {
		t.Errorf("expected default intensity %q, got %q", "moderate", e.Intensity)
	}
	if e.DurationSeconds != 45 {
		t.Errorf("expected default duration_seconds %d, got %d", 45, e.DurationSeconds)
	}
}

// TestExerciseConfig_Categories verifies every exercise in exercises.json has a category set.
// This guards against accidentally adding exercises without a category.
func TestExerciseConfig_Categories(t *testing.T) {
	exercises, err := LoadExercises("exercises.json")
	if err != nil {
		t.Fatalf("LoadExercises failed: %v", err)
	}

	for _, e := range exercises {
		if e.Category == "" {
			t.Errorf("exercise %q has no category", e.Name)
		}
	}
}

// TestExerciseConfig_BubbleOverride verifies that BubbleTextOverride takes precedence
// over the default "Let's do X!\nReps" format.
func TestExerciseConfig_BubbleOverride(t *testing.T) {
	e := ExerciseConfig{
		Name:               "Stand Up & Stretch",
		Reps:               "",
		BubbleTextOverride: "Stand up! Reach for the ceiling, hold 10s.",
	}

	got := e.BubbleText()
	want := "Stand up! Reach for the ceiling, hold 10s."
	if got != want {
		t.Errorf("BubbleText() = %q, want %q", got, want)
	}
}

// TestExerciseConfig_Microbreaks verifies exercises.json contains at least 3 microbreak exercises.
// This ensures the microbreak feature is actually populated with content.
func TestExerciseConfig_Microbreaks(t *testing.T) {
	exercises, err := LoadExercises("exercises.json")
	if err != nil {
		t.Fatalf("LoadExercises failed: %v", err)
	}

	count := 0
	for _, e := range exercises {
		if e.IsMicrobreak {
			count++
		}
	}

	if count < 3 {
		t.Errorf("expected at least 3 microbreak exercises, got %d", count)
	}
}
