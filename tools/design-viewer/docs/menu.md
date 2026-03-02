---
component: MenuState
source: menu.go
type: state-machine
---

# MenuState

Owns the exercise flow state machine. Handles keyboard input per mode, processes watcher events for auto-prompting, tracks exercise progress and persistence.

## Modes

Idle: Coffee sip or wondering animation, Tab opens menu.

Menu: Overlay with Start Exercise / Summary options, arrow keys navigate, Enter selects, Esc returns to previous mode.

Prompting: Waving character with "Time to exercise!" bubble. Y/Enter accepts, N/Esc dismisses (starts cooldown), Tab opens menu.

PumpUp: Fist pump animation plays once, completion callback triggers countdown. No input handled â€" auto-transitions.

Countdown: 3-2-1 ticker before exercise starts. Esc pauses.

Exercising: Looping exercise animation with speech bubble. Tab advances to next exercise, Esc pauses. Auto-advances after ExerciseDuration (45s default).

Paused: Character frozen. Enter finishes round (shows summary), Esc resumes to previous mode.

Summary: Round summary overlay. Enter/Esc dismisses, clears round, returns to idle.

ExerciseLog: Persistent log with tabs (Today/Week/Stats/Clear). Arrow keys navigate, Enter confirms clear.

## HandleEvent

Processes watcher events for auto-prompting and cat alerts. During exercise modes, turn_complete and ask_user events trigger cat alert notification. In prompting mode, success/error/ask_user/plan_approved/quest events auto-dismiss (user attention needed elsewhere).

Resets ConsecutiveToolCalls on user activity (quest, ask_user). Increments on reading/bash/writing/todowrite events. Triggers prompt when streak reaches threshold (default 3).

Triggers on plan_start, permission_escalation, spawn_agent, plan_approved events when idle. Respects CooldownSeconds after explicit dismiss. Sets Mode=Prompting, starts wave animation.

## HandleInput

Dispatches to mode-specific handler. Each handler checks IsKeyPressed for relevant keys, returns true if consumed.

### handleIdleInput

Tab â†' ModeMenu.

### handlePromptingInput

Y/Enter â†' advance exercise + pump up. N/Esc â†' dismiss + idle. Tab â†' menu.

### handleMenuInput

Esc â†' previous mode. Up/W and Down/S â†' cycle options. Enter/Space â†' select (Start Exercise â†' pump up, Summary â†' exercise log).

### handleExercisingInput

Tab â†' complete current + advance + pump up. Esc â†' pause.

### handlePausedInput

Enter â†' complete + summary. Esc â†' resume.

### handleSummaryInput

Enter/Esc â†' finish round + idle.

### handleExerciseLogInput

Left/Right â†' cycle tabs. Up/Down â†' scroll entries. Enter on Clear tab requires confirmation. Esc â†' back to previous mode.

## Exercise selection

advanceExercise builds candidate list excluding last 2 exercises (RecentExercises), picks random from candidates. Falls back to all exercises if no candidates (only 1-2 defined).

## Persistence

completeCurrentExercise creates CompletedExercise record, appends to CurrentRound, calls ExerciseLog.AddEntries immediately (survives window close). Requires ExerciseTimer >= 10s to count (prevents skipped exercises from polluting stats).

finishRound clears CurrentRound after summary dismiss.
