package main

import "testing"

// makeTestExercise returns an ExerciseConfig for use in tests.
func makeTestExercise(name string, durationSeconds int) ExerciseConfig {
	return ExerciseConfig{
		Name:            name,
		AnimRow:         3,
		Reps:            "10 reps",
		Category:        "energy",
		Intensity:       "moderate",
		DurationSeconds: durationSeconds,
	}
}

// makeTestMenuState returns a MenuState with one exercise loaded, for tests.
func makeTestMenuState() *MenuState {
	exercises := []ExerciseConfig{
		makeTestExercise("Chair Dips", 45),
	}
	return NewMenuState(exercises)
}

// TestMenuState_StandUpFlow_SkipsPumpUp verifies STANDUP_SKIPS_PUMPUP:
// after TriggerBreak(BreakStandUp), accepting goes directly to ModeExercising, not ModePumpUp.
func TestMenuState_StandUpFlow_SkipsPumpUp(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()
	ex := makeTestExercise("Calf Raises", 30)

	m.TriggerBreak(BreakStandUp, ex, anim)
	if m.Mode != ModePrompting {
		t.Fatalf("expected ModePrompting before accept, got %v", m.Mode)
	}

	// Simulate user accepting — AcceptPrompt is the extracted logic from handlePromptingInput
	m.AcceptPrompt(anim)

	if m.Mode != ModeExercising {
		t.Errorf("expected ModeExercising after accepting BreakStandUp (skip pump-up), got %v", m.Mode)
	}
}

// TestMenuState_NonStandUp_GoesThroughPumpUp verifies that non-stand-up breaks
// go through ModePumpUp when accepted (not directly to ModeExercising).
func TestMenuState_NonStandUp_GoesThroughPumpUp(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()
	ex := makeTestExercise("Chair Dips", 45)

	m.TriggerBreak(BreakMicrobreak, ex, anim)
	m.AcceptPrompt(anim)

	if m.Mode != ModePumpUp {
		t.Errorf("expected ModePumpUp after accepting BreakMicrobreak, got %v", m.Mode)
	}
}

// TestMenuState_AllBusyNoTrigger verifies EVENT_ALL_BUSY_NO_TRIGGER:
// HandleEvent(EventAllSessionsBusy) no longer triggers ModePrompting.
// The break scheduler now owns triggering via TriggerBreak.
func TestMenuState_AllBusyNoTrigger(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()

	m.HandleEvent(Event{Type: EventAllSessionsBusy}, anim)

	if m.Mode != ModeIdle {
		t.Errorf("expected ModeIdle after EventAllSessionsBusy (scheduler owns triggering now), got %v", m.Mode)
	}
}

// TestMenuState_ManualStart_SetsBreakFull verifies that the manual Tab→Menu→Start
// flow sets LastBreakType=BreakFull.
func TestMenuState_ManualStart_SetsBreakFull(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()

	// Simulate the menu start path (what handleMenuInput does when Enter is pressed on StartExercise)
	m.startExerciseFromMenu(anim)

	if m.LastBreakType != BreakFull {
		t.Errorf("expected LastBreakType=BreakFull after manual start, got %v", m.LastBreakType)
	}
	// Should be in ModePumpUp (normal flow for manual start)
	if m.Mode != ModePumpUp {
		t.Errorf("expected ModePumpUp after manual start, got %v", m.Mode)
	}
}

// TestMenuState_TriggerBreak_SnapshotsDuration verifies that ExerciseDuration is taken
// from exercise.DurationSeconds at TriggerBreak time, not from the global default.
func TestMenuState_TriggerBreak_SnapshotsDuration(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()

	// Default is 45.0
	if m.ExerciseDuration != 45.0 {
		t.Fatalf("expected default ExerciseDuration=45.0, got %v", m.ExerciseDuration)
	}

	ex := makeTestExercise("Knee Raises", 30) // different from default
	m.TriggerBreak(BreakMicrobreak, ex, anim)

	if m.ExerciseDuration != 30.0 {
		t.Errorf("expected ExerciseDuration=30.0 after TriggerBreak with exercise.DurationSeconds=30, got %v", m.ExerciseDuration)
	}
}

// TestMenuState_TriggerBreak_StoresExercise verifies that TriggerBreak stores the
// scheduler-chosen exercise as CurrentExercise (by matching Name).
func TestMenuState_TriggerBreak_StoresExercise(t *testing.T) {
	exercises := []ExerciseConfig{
		makeTestExercise("Chair Dips", 45),
		makeTestExercise("Arm Circles", 60),
	}
	m := NewMenuState(exercises)
	anim := NewAnimationSystem()

	// Pick the second exercise (index 1)
	target := exercises[1]
	m.TriggerBreak(BreakFull, target, anim)

	if m.CurrentExercise != 1 {
		t.Errorf("expected CurrentExercise=1 (Arm Circles), got %d", m.CurrentExercise)
	}
}

// TestMenuState_AutoDismiss_SetsFlag verifies that when a Claude event arrives
// during ModePrompting (e.g. EventAskUser), HandleEvent sets WasAutoDismissed=true
// and returns to ModeIdle — signalling the main loop to skip the cooldown penalty.
func TestMenuState_AutoDismiss_SetsFlag(t *testing.T) {
	autoDismissEvents := []EventType{
		EventSuccess,
		EventError,
		EventAskUser,
		EventPlanApproved,
		EventQuest,
	}

	for _, evType := range autoDismissEvents {
		t.Run(evType.String(), func(t *testing.T) {
			m := makeTestMenuState()
			anim := NewAnimationSystem()

			// Put the menu into ModePrompting (as if a break was triggered)
			ex := makeTestExercise("Arm Circles", 30)
			m.TriggerBreak(BreakFull, ex, anim)
			if m.Mode != ModePrompting {
				t.Fatalf("expected ModePrompting before event, got %v", m.Mode)
			}

			// Deliver the Claude event that should auto-dismiss
			m.HandleEvent(Event{Type: evType}, anim)

			if m.Mode != ModeIdle {
				t.Errorf("expected ModeIdle after auto-dismiss event %v, got %v", evType, m.Mode)
			}
			if !m.WasAutoDismissed {
				t.Errorf("expected WasAutoDismissed=true after auto-dismiss event %v, got false", evType)
			}
		})
	}
}

// TestMenuState_ManualDismiss_DoesNotSetFlag verifies that the manual N/Esc path
// (dismissPrompt) does NOT set WasAutoDismissed — only auto-dismiss does.
func TestMenuState_ManualDismiss_DoesNotSetFlag(t *testing.T) {
	m := makeTestMenuState()
	anim := NewAnimationSystem()

	ex := makeTestExercise("Chair Dips", 45)
	m.TriggerBreak(BreakFull, ex, anim)

	// Simulate manual dismiss (what handlePromptingInput calls on N/Esc)
	m.dismissPrompt()
	anim.StartIdleSequence()

	if m.WasAutoDismissed {
		t.Error("expected WasAutoDismissed=false after manual dismissPrompt(), got true")
	}
	if m.Mode != ModeIdle {
		t.Errorf("expected ModeIdle after dismissPrompt(), got %v", m.Mode)
	}
}

// TestMenuState_TriggerBreak_UnknownExercise_Appended verifies that if the scheduler
// picks an exercise not in the current list, it gets appended and used.
func TestMenuState_TriggerBreak_UnknownExercise_Appended(t *testing.T) {
	m := makeTestMenuState() // has 1 exercise: Chair Dips
	anim := NewAnimationSystem()
	initialCount := len(m.Exercises)

	newEx := makeTestExercise("Wall Sit", 30) // not in the list
	m.TriggerBreak(BreakMicrobreak, newEx, anim)

	if len(m.Exercises) != initialCount+1 {
		t.Errorf("expected exercise list to grow by 1, got length %d (was %d)", len(m.Exercises), initialCount)
	}
	last := m.Exercises[len(m.Exercises)-1]
	if last.Name != "Wall Sit" {
		t.Errorf("expected last exercise to be 'Wall Sit', got %q", last.Name)
	}
	if m.CurrentExercise != len(m.Exercises)-1 {
		t.Errorf("expected CurrentExercise to point to appended exercise, got %d", m.CurrentExercise)
	}
}
