# DESIGN.md — Claude Gym

## System Architecture

Claude Gym is a health companion for Claude Code users. It monitors all active Claude sessions, tracks how long the user has been working, and prompts desk exercises and microbreaks at smart intervals — delivered via system notifications and a menubar presence so the user never has to watch a window.

Four subsystems communicate in one direction:

```
Filesystem → Watcher Layer → Activity + Scheduling → Platform + UI
```

The **watcher layer** detects session events from JSONL logs. The **activity tracker** combines session state with idle detection to know how long the user has been working. The **break scheduler** decides when to prompt and what kind of break. The **platform layer** delivers the prompt (notification, tray update, window focus). The **Raylib UI** handles the exercise flow once the user engages.

### Component Map

```
┌──────────────────────────────────────────────────────────────────────┐
│                        Game Loop (main.go)                           │
│                                                                      │
│  ┌──────────────┐  ┌──────────────┐  ┌────────────────────────────┐ │
│  │  MenuState    │  │ AnimationSys │  │    Renderer                │ │
│  │  (menu.go)    │  │ (animations) │  │ (renderer*.go)             │ │
│  │              ◄───┤              │  │ (biome_office.go)          │ │
│  │  Exercise     │  │  Sprite      │  │                            │ │
│  │  flow FSM     │  │  frames      │  │  Draws everything          │ │
│  └──────┬───────┘  └──────────────┘  └────────────────────────────┘ │
│         │ TriggerBreak() from scheduler                              │
│         │ HandleEvent() for cat alerts                               │
│         │                                                            │
│  ┌──────────────────────────────────────────────────────────────┐    │
│  │  NEW: Scheduling Layer                                       │    │
│  │                                                               │    │
│  │  ActivityTracker ← polls StatusSynthesizer + IdleDetector     │    │
│  │       ↓ ActivitySnapshot                                      │    │
│  │  BreakScheduler → decides WHEN (micro vs full vs stand-up)    │    │
│  │       ↓ BreakDecision                                         │    │
│  │  ExercisePicker → decides WHAT (category, profile, sequence)  │    │
│  └──────────────────────────────────────────────────────────────┘    │
│                                                                      │
│  ┌──────────────────────────────────────────────────────────────┐    │
│  │  NEW: Platform Layer                                          │    │
│  │                                                               │    │
│  │  TrayManager   — menubar icon, tooltip, dropdown menu         │    │
│  │  Notifier      — system notifications + sound                 │    │
│  │  IdleDetector   — keyboard/mouse idle time (platform-native)  │    │
│  │  Window mgmt   — ShowWindow, SetWindowFocused (Raylib)        │    │
│  └──────────────────────────────────────────────────────────────┘    │
│                                                                      │
│  ┌──────────────────────────────────────────────────────────────┐    │
│  │              Watcher Layer (UNCHANGED)                         │    │
│  │                                                               │    │
│  │  Live mode:  SessionManager → SessionTracker(s)               │    │
│  │              → DirWatcher (fsnotify)                           │    │
│  │              → StatusSynthesizer                               │    │
│  │                                                               │    │
│  │  Replay mode: ReplayWatcher (reads file sequentially)         │    │
│  │                                                               │    │
│  │  Both share: SessionParseState (JSONL parsing logic)          │    │
│  └──────────────────────────────────────────────────────────────┘    │
└──────────────────────────────────────────────────────────────────────┘
```

### Why These Boundaries

**Watcher ↔ Game Loop boundary:** The `chan Event` channel. The game loop never touches files. The watcher never touches Raylib. Events are the only contract. This means the watcher can be completely replaced (polling → fsnotify → something else) without touching any rendering code.

**SessionManager ↔ SessionTracker boundary:** SessionManager owns the *collection* of sessions and the aggregate trigger. SessionTracker owns one file's reading, parsing, and state. A SessionTracker doesn't know other sessions exist. This means adding/removing sessions is SessionManager's concern alone.

**DirWatcher ↔ SessionManager boundary:** DirWatcher knows about filesystems. SessionManager knows about sessions. DirWatcher emits file paths; SessionManager decides what to do with them (create tracker? notify existing tracker?).

**Parsing ↔ State boundary:** `SessionParseState` methods parse JSONL lines into Events. `SessionState` tracks which phase a session is in. Parsing doesn't know about state machines. State machines don't know about JSON. This split enables: parsing is reused between live and replay mode.

**ActivityTracker ↔ BreakScheduler boundary:** ActivityTracker is a pure data aggregator — it combines signals into "how long has user been working." It has no opinions about breaks. BreakScheduler is a pure decision function — given a snapshot and config, should we prompt? Neither knows about notifications, tray, or UI.

**BreakScheduler ↔ MenuState boundary:** The scheduler decides WHEN to prompt. MenuState owns the exercise flow once triggered. The scheduler calls `MenuState.TriggerBreak()` — a single entry point. MenuState doesn't know about sitting time, idle detection, or scheduling logic.

**ExercisePicker ↔ MenuState boundary:** ExercisePicker decides WHAT exercise to do. It knows about categories, profiles, progressive sequences. MenuState just receives an exercise and runs the flow. This replaces the current `advanceExercise()` random selection.

**Platform Layer ↔ Everything Else:** TrayManager, Notifier, and IdleDetector wrap platform-specific APIs behind simple Go interfaces. Nothing above them knows about osascript, systray, or kqueue. If a platform API is unavailable, the component degrades gracefully (no crash, just reduced functionality).

---

## New Component Contracts

### HealthConfig (`health_config.go`)

```
CONTRACT: HealthConfig

GUARANTEES:
  - Loads from os.UserConfigDir()/claude-gym/config.json
  - Missing file → creates with defaults and returns defaults
  - Invalid JSON → logs warning, returns defaults
  - Missing fields in valid JSON → filled with defaults (forward-compatible)
  - Reload() re-reads from disk without restart
  - All duration fields are in human units (minutes/seconds) in JSON,
    converted to time.Duration for internal use

EXPECTS:
  - os.UserConfigDir() returns a valid path
  - File permissions allow read/write in config dir

FAILURE BEHAVIOR:
  - Config dir doesn't exist → creates it (os.MkdirAll)
  - Config dir not writable → logs warning, uses defaults, skips save
  - JSON has unknown fields → ignores them (forward-compatible)

DOES NOT:
  - Validate exercise definitions (ExercisePicker's job)
  - Apply config changes to running components (caller's job on reload)
  - Own display settings (existing Config struct in config.go handles that)

KNOWN LIMITATIONS:
  - No file watcher on config — reload is manual (tray menu item)
  - No schema validation beyond JSON parsing
```

Default config:
```json
{
  "profile": "gentle",
  "microbreak_interval_minutes": 20,
  "full_exercise_interval_minutes": 60,
  "claude_busy_threshold_seconds": 120,
  "max_sitting_minutes": 90,
  "cooldown_after_dismiss_minutes": 5,
  "sound_enabled": true,
  "notifications_enabled": true
}
```

Platform paths:
- macOS: `~/Library/Application Support/claude-gym/config.json`
- Linux: `~/.config/claude-gym/config.json`
- Windows: `%APPDATA%/claude-gym/config.json`

### ExerciseConfig changes (`exercises.go`, `exercises.json`)

```
CONTRACT: ExerciseConfig (extended)

NEW FIELDS:
  - category: string      // "back-relief", "hip-opener", "posture-reset",
                           // "energy", "stand-up" (default: "energy")
  - intensity: string      // "gentle", "moderate", "active" (default: "moderate")
  - duration_seconds: int  // exercise display duration (default: 45)
  - is_microbreak: bool    // true = 30s stretch, false = full exercise (default: false)
  - bubble_text: string    // optional override for BubbleText() (default: auto-generated)

BACKWARD COMPATIBILITY:
  - All new fields have defaults when absent in JSON
  - Existing exercises.json without new fields works unchanged
  - category defaults to "energy", intensity to "moderate"

PROFILES:
  - "gentle": only exercises with intensity "gentle"
  - "moderate": exercises with intensity "gentle" or "moderate"
  - "active": all exercises
```

### IdleDetector (`idle_detector.go`)

```
CONTRACT: IdleDetector

GUARANTEES:
  - IdleDuration() returns time since last keyboard/mouse input
  - Available() returns true if platform idle detection is supported
  - Thread-safe (can be called from game loop)
  - On unsupported platforms, returns (0, false) — never crashes

EXPECTS:
  - Called periodically (game loop polls it)

FAILURE BEHAVIOR:
  - Platform API unavailable → Available() returns false, IdleDuration()
    returns (0, false)
  - Platform API errors → returns (0, false), logs once

DOES NOT:
  - Track sessions or events
  - Make scheduling decisions
  - Store history

KNOWN LIMITATIONS:
  - macOS + Windows only via lextoumbourou/idle library
  - Linux support incomplete in upstream lib
  - When unavailable, ActivityTracker falls back to session-event-based
    idle estimation (no session events for 5+ min = probably away)
```

Interface:
```go
type IdleDetector interface {
    IdleDuration() (time.Duration, bool)  // duration, available
    Available() bool
}
```

### ActivityTracker (`activity_tracker.go`)

```
CONTRACT: ActivityTracker

GUARANTEES:
  - Snapshot() returns an ActivitySnapshot — a value type, safe to copy
  - Tracks cumulative sitting time (resets after 5+ min of idle/inactivity)
  - Tracks working duration (resets when RecordBreak() is called)
  - RecordBreak(BreakStandUp) resets BOTH WorkingDuration AND SittingDuration
    (user physically stood up — sitting timer restarts)
  - RecordBreak(BreakMicrobreak|BreakFull) resets only WorkingDuration
  - RecordDismiss() records dismiss time for cooldown tracking
  - Tracks how long all sessions have been continuously busy:
    BusyDuration resets to 0 when AllSessionsBusy transitions false→true,
    then increments. If busy flickers (2-busy → 1-busy → 2-busy), resets.
  - BreakInProgress is set true by StartBreak(), false by RecordBreak()
    (prevents double-trigger while exercise flow is active)
  - Combines IdleDetector + StatusSynthesizer into a unified activity picture
  - When IdleDetector is unavailable, uses session events as proxy:
    "no events for 5+ min" = user probably away
  - Detects midnight rollover: resets daily progressive state when
    local calendar day changes (checked on each Update())

EXPECTS:
  - Update() called every frame from game loop (main thread only)
  - StartBreak() called when TriggerBreak() fires (before exercise flow)
  - RecordBreak(breakType) called when user completes an exercise or microbreak
  - RecordDismiss() called when user dismisses a prompt (N/Esc)
  - StatusSynthesizer provided at construction

FAILURE BEHAVIOR:
  - IdleDetector unavailable → falls back to session-event-based estimation
  - StatusSynthesizer has no sessions → SittingDuration still tracks via idle

DOES NOT:
  - Decide when to prompt (BreakScheduler's job)
  - Select exercises (ExercisePicker's job)
  - Know about notifications, tray, or UI
  - Persist any state (resets on restart)

KNOWN LIMITATIONS:
  - Session-event-based idle estimation has a 5-minute dead zone
    (user could leave desk and come back within 5 min undetected)
  - Sitting time resets on app restart
```

Snapshot type:
```go
type ActivitySnapshot struct {
    SittingDuration    time.Duration  // time at desk since last long idle
    WorkingDuration    time.Duration  // time since last exercise/microbreak
    AllSessionsBusy    bool           // all Claude sessions working right now
    BusyDuration       time.Duration  // how long all-busy state has persisted continuously
    IsUserActive       bool           // recent keyboard/mouse or session activity
    LastBreakTime      time.Time      // when user last did any break
    LastBreakType      BreakType      // what kind of break it was
    LastDismissTime    time.Time      // when user last dismissed a prompt (N/Esc)
    BreakInProgress    bool           // true between TriggerBreak() and exercise completion
}
```

### BreakScheduler (`break_scheduler.go`)

```
CONTRACT: BreakScheduler

GUARANTEES:
  - Evaluate() is a pure function: (ActivitySnapshot, HealthConfig, now) → BreakDecision
  - No side effects, no I/O, no state mutation
  - All temporal state lives in ActivitySnapshot (LastDismissTime, BreakInProgress, etc.)
  - Returns BreakNone when:
    - BreakInProgress is true (exercise flow already active), OR
    - AllSessionsBusy is false, OR
    - BusyDuration < ClaudeBusyThreshold, OR
    - No interval threshold exceeded
  - Returns BreakMicrobreak when:
    (a) WorkingDuration > MicrobreakInterval, AND
    (b) AllSessionsBusy for > ClaudeBusyThreshold, AND
    (c) now - LastDismissTime > CooldownAfterDismiss (not in cooldown)
  - Returns BreakFull when:
    (a) WorkingDuration > FullExerciseInterval, AND
    (b) AllSessionsBusy for > ClaudeBusyThreshold, AND
    (c) now - LastDismissTime > CooldownAfterDismiss (not in cooldown)
  - Returns BreakStandUp when:
    (a) SittingDuration > MaxSittingMinutes, AND
    (b) AllSessionsBusy for > ClaudeBusyThreshold
    (this overrides cooldown — health trumps convenience)
  - Priority: BreakStandUp > BreakFull > BreakMicrobreak
  - Microbreaks and full exercises alternate naturally based on intervals

EXPECTS:
  - Called every frame from game loop with fresh ActivitySnapshot
  - Caller calls ActivityTracker.StartBreak() before acting on non-None decision
  - Caller calls ActivityTracker.RecordBreak() after user completes break
  - Caller calls ActivityTracker.RecordDismiss() after user dismisses prompt

FAILURE BEHAVIOR:
  - N/A — pure function, cannot fail

DOES NOT:
  - Track time (ActivityTracker's job)
  - Select exercises (ExercisePicker's job)
  - Know about UI, notifications, or tray
  - Maintain state between calls (truly stateless — all state in snapshot)
```

Types:
```go
type BreakType int

const (
    BreakNone       BreakType = iota
    BreakMicrobreak           // 30s stretch, stand-up reminder
    BreakFull                 // full exercise session
    BreakStandUp              // "stand up" reminder (health override)
)

type BreakDecision struct {
    Type   BreakType
    Reason string    // human-readable: "20 min working", "90 min sitting"
}
```

### ExercisePicker (`exercise_picker.go`)

```
CONTRACT: ExercisePicker

GUARANTEES:
  - Pick() returns an exercise appropriate for the break type and profile
  - Filters by intensity: gentle profile sees only gentle exercises;
    moderate sees gentle + moderate; active sees all
  - Filters by is_microbreak: microbreaks get is_microbreak=true exercises;
    full sessions get is_microbreak=false exercises
  - BreakStandUp always selects from category "stand-up"
  - Progressive selection: tracks categories done today, prefers uncovered
    categories before repeating. Within a category, avoids last 2 exercises.
  - If no exercises match filters, falls back to any exercise at the
    profile's intensity level (never returns nil)
  - PickSequence(n) returns a progressive sequence of n exercises for a
    full session (not random — builds from gentle to moderate within session)

EXPECTS:
  - exercises.json loaded and non-empty
  - Profile is one of: "gentle", "moderate", "active"

FAILURE BEHAVIOR:
  - No exercises match filters → widens filter (drop category preference,
    then drop intensity filter) until something matches
  - Empty exercise list → returns a hardcoded "Stand Up & Stretch" fallback

DOES NOT:
  - Track time or decide when to prompt (BreakScheduler's job)
  - Know about notifications or UI
  - Persist state beyond current session (today's history is in-memory;
    ExerciseLog handles persistence)

KNOWN LIMITATIONS:
  - Progressive sequence resets on app restart
  - "Today" is based on local calendar day, not 24h window
  - Midnight rollover: ExercisePicker must call ResetDaily() when
    ActivityTracker detects a day change. Without this, category
    history from yesterday carries over and selection is skewed.
    ActivityTracker detects day change in Update() and exposes
    DayChanged() bool for callers.
```

### TrayManager (`tray_manager.go`)

```
CONTRACT: TrayManager

GUARANTEES:
  - Displays menubar icon on macOS, system tray on Linux/Windows
  - Tooltip updates dynamically: "<N> stretches today · Sitting <X>m"
  - Menu items:
    - Profile: <current> (submenu: Gentle, Moderate, Active — checkmarks)
    - Reload Config
    - ─────────────
    - Quit
  - Profile change writes to HealthConfig and triggers reload callback
  - Reload Config triggers config reload callback
  - Quit triggers clean shutdown
  - Init() returns (start, end) functions compatible with RunWithExternalLoop
  - All methods are goroutine-safe

EXPECTS:
  - Called from main thread (macOS requirement for Cocoa APIs)
  - start() called after Raylib window init
  - end() called before process exit

FAILURE BEHAVIOR:
  - systray init fails → logs warning, app continues without tray
    (the Raylib window still works as before)
  - Tooltip update fails → silently ignored

DOES NOT:
  - Make scheduling decisions
  - Track activity
  - Own the exercise flow
  - Display notifications (Notifier's job)

KNOWN LIMITATIONS:
  - macOS may require app bundle structure for tray to appear
    (SystrayApp.app/Contents/). If running from bare binary, tray
    may not show. Fallback: app still works via window.
  - Linux requires DBus/AppIndicator support

RISK: systray + GLFW (Raylib) on macOS
  Both use Cocoa/NSApp. RunWithExternalLoop is designed for this,
  but interaction is not guaranteed stable. REQUIRED: build a minimal
  proof-of-concept (systray icon + Raylib window in one binary on
  macOS) BEFORE implementing the full feature. If PoC crashes:
  fallback is separate tray process communicating via unix socket,
  or tray-less mode (window-only, like current behavior).
```

### Notifier (`notifier.go`)

```
CONTRACT: Notifier

GUARANTEES:
  - NotifyBreak(title, message) sends a system notification
  - AlertBreak(title, message) sends notification + plays sound
  - Respects HealthConfig: notifications_enabled and sound_enabled
  - When notifications disabled, methods are no-ops (return nil)
  - Uses native OS notification system (macOS Notification Center,
    Linux libnotify, Windows toast)

EXPECTS:
  - gen2brain/beeep library available
  - macOS: osascript or terminal-notifier accessible

FAILURE BEHAVIOR:
  - Notification API fails → logs warning, returns error
  - Sound playback fails → notification still sent, logs warning
  - Notification permission denied (macOS) → logs warning, returns error

DOES NOT:
  - Track notification history
  - Handle notification click callbacks (OS limitation with beeep)
  - Display in-app UI
  - Decide when to notify (caller's job)

KNOWN LIMITATIONS:
  - beeep on macOS uses osascript — no action buttons on notifications
  - No click-to-open-window support (would require terminal-notifier
    with custom callback, or a more complex notification library)
  - Notification rate is controlled by caller, not internally
```

---

## Existing Component Contracts (unchanged)

### DirWatcher (`dir_watcher.go`)

```
CONTRACT: DirWatcher

GUARANTEES:
  - Watches ~/.claude/projects/ and all immediate subdirectories
  - Emits file paths on Changes channel for Create and Write events
  - Automatically adds watches for new subdirectories as they appear
  - Only emits for *.jsonl files (not agent-* prefixed)
  - Channel is buffered (64); if full, notifications are dropped (not blocked)

EXPECTS:
  - ~/.claude/projects/ directory exists at Start() time
  - Caller drains the Changes channel

FAILURE BEHAVIOR:
  - Base dir doesn't exist → returns error from Start()
  - Subdirectory deleted → removes watch, logs, continues
  - fsnotify error → logs to stderr, continues watching other dirs
  - Permission error on subdir → skips it, logs, continues

DOES NOT:
  - Read file contents
  - Parse JSONL
  - Track file positions or session state
  - Filter by modification time (SessionManager's job)

KNOWN LIMITATIONS:
  - On macOS, fsnotify uses kqueue — one fd per watched directory.
    With ~50 project dirs this is fine. At 1000+ dirs, fd pressure.
  - Rapid writes may be coalesced into one notification. Caller must
    read ALL new bytes, not assume one notification = one new line.
  - Does not recurse deeper than one level below projects/.
```

### DeltaReader (internal to SessionTracker, in `session.go`)

```
CONTRACT: DeltaReader

GUARANTEES:
  - ReadNew() returns only complete lines (terminated by \n)
  - Incomplete trailing data is buffered until next ReadNew() call
  - File is opened, read, and closed within each ReadNew() call (no held fds)
  - Detects file truncation (size < lastPos) and resets to beginning
  - Returns empty slice and nil error if no new complete lines exist
  - NewDeltaReaderAtEnd() starts at current EOF — only lines written
    AFTER creation are returned (used by live sessions to skip history)
  - NewDeltaReader() starts at position 0 (used by replay mode)

EXPECTS:
  - File path set at construction and does not change
  - Caller calls ReadNew() when notified of file changes (not on a timer)

FAILURE BEHAVIOR:
  - File doesn't exist → returns (nil, nil) — file may appear later
  - File unreadable (permissions) → returns (nil, error)
  - Partial line buffer exceeds 10MB → discards buffer, resets lastPos
    to current file size, returns (nil, nil)
  - File truncated (size < lastPos) → resets lastPos to 0, clears
    partial buffer, re-reads from beginning

DOES NOT:
  - Parse JSON or understand JSONL format
  - Track sessions or state
  - Hold file descriptors between calls
  - Notify anyone of changes (it's pull-based)
```

### SessionState (in `session.go`)

```
CONTRACT: SessionState

STATES:
  ClaudeWorking  — Claude is actively running (tools, thinking, writing)
  UserNeeded     — Claude finished or asking; user attention required
  Dormant        — No events for 30 minutes; doesn't affect aggregate trigger

TRANSITIONS:
  Any → ClaudeWorking:
    On: EventThinking, EventReading, EventWriting, EventBash,
        EventSpawnAgent, EventThinkHard, EventPlanStart
  Any → UserNeeded:
    On: EventQuest, EventAskUser, EventTurnComplete, EventSuccess,
        EventError, EventPlanApproved, EventPermissionEscalation
  Any → Dormant:
    On: CheckDormancy(now) when now - LastEventTime > 30 minutes

GUARANTEES:
  - State is always exactly one of the three defined states
  - Every Transition() call updates LastEventTime
  - Pure logic — no I/O, no goroutines, no side effects
  - Transition out of Dormant works normally (any event wakes it up)

EXPECTS:
  - Caller feeds events via Transition(eventType)
  - Caller calls CheckDormancy(now) periodically (e.g., every 60s)

DOES NOT:
  - Know about other sessions
  - Make trigger decisions
  - Read files or parse JSONL
```

### SessionTracker (in `session.go`)

```
CONTRACT: SessionTracker

GUARANTEES:
  - ProcessChanges() reads new lines, parses JSONL, updates session
    state, and returns all parsed Events
  - Maintains per-session parse state (tokens, todos, agents, plan
    approval, permission mode) via embedded SessionParseState
  - Session state machine updated for every successfully parsed event
  - State() returns current SessionStatus

EXPECTS:
  - Valid file path at construction
  - Caller calls ProcessChanges() when file modification detected
  - Caller calls CheckDormancy(now) periodically

FAILURE BEHAVIOR:
  - DeltaReader returns no lines → returns empty events, state unchanged
  - JSON parse error on a line → skips that line (matches current behavior)
  - File disappears → returns empty events, session eventually goes Dormant

DOES NOT:
  - Watch for file changes (DirWatcher's job)
  - Know about other sessions
  - Make aggregate trigger decisions
  - Manage its own lifecycle (SessionManager creates/removes it)
```

### SessionManager (`session_manager.go`)

```
CONTRACT: SessionManager

GUARANTEES:
  - Watches all of ~/.claude/projects/ via DirWatcher
  - Creates SessionTrackers only for files modified after startTime
  - Forwards only actionable events (8 types) through the Events channel;
    noisy events (EventThinking, EventReading, EventBash, etc.) are
    absorbed by StatusSynthesizer for activity tracking
  - Updates StatusSynthesizer with every event for game loop polling
  - Emits EventAllSessionsBusy when:
    (a) at least 1 non-dormant session exists, AND
    (b) ALL non-dormant sessions are in ClaudeWorking state, AND
    (c) this condition was NOT true on the previous evaluation
        (edge-triggered: fires once per false→true transition)
  - Runs dormancy sweep every 60 seconds

EXPECTS:
  - Game loop drains the Events channel
  - Start() called once from main()

FAILURE BEHAVIOR:
  - DirWatcher fails to start → returns error from Start()
  - Individual session read fails → that session skipped, others unaffected
  - All sessions go dormant → no trigger emitted, system quiescent

DOES NOT:
  - Manage exercise flow (MenuState's job)
  - Render anything
  - Handle replay mode (separate code path)
  - Know about animations, UI, or Raylib

KNOWN LIMITATIONS:
  - Edge-triggered: if cgym starts while all sessions are already mid-work,
    trigger won't fire until at least one session transitions to UserNeeded
    and back to ClaudeWorking.
  - Sessions active before cgym starts are invisible until their
    next write. Gap is at most one event (seconds).
```

### StatusSynthesizer (`status_synthesizer.go`)

```
CONTRACT: StatusSynthesizer

GUARANTEES:
  - Snapshot() returns a ClaudeStatus copy (safe from any goroutine)
  - Update() recomputes status from session map + latest event
  - ClaudeActivity reflects the most recent event type (coding, running,
    thinking, waiting, or idle)
  - ActiveSessions counts non-dormant sessions
  - BusySessions counts sessions in ClaudeWorking state
  - actionableEventTypes defines the 8 event types forwarded through
    the channel; all others are absorbed here

EXPECTS:
  - Update() called only from SessionManager.run() goroutine
  - Snapshot() called from game loop (or any thread)

DOES NOT:
  - Make trigger decisions (SessionManager's job)
  - Forward events (just stores snapshots)
  - Know about MenuState or animations
```

### SessionParseState (extracted from `watcher.go`)

```
CONTRACT: SessionParseState

GUARANTEES:
  - parseLine(line) returns []Event for any valid JSONL line
  - Maintains per-session mutable state across parse calls:
    LastTokenUsage, CurrentTodos, ActiveTaskAgents,
    PendingPlanApproval, LastPermissionMode, EscalationArmed
  - Invalid JSON lines return nil (no error, no panic)

EXPECTS:
  - Lines are complete (terminated by \n, no partial JSON)
  - Caller initializes ActiveTaskAgents map before first use

FAILURE BEHAVIOR:
  - Malformed JSON → returns nil
  - Unknown message type → returns nil
  - Unknown tool name → returns Event with generic details

DOES NOT:
  - Read files (DeltaReader's job)
  - Track session lifecycle state (SessionState's job)
  - Know about other sessions or aggregate triggers
```

---

## MenuState Changes

```
CHANGE: Exercise trigger source

BEFORE:
  MenuState.HandleEvent() triggers on EventAllSessionsBusy directly.
  Exercise selection: random pick avoiding last 2.

AFTER:
  BreakScheduler calls MenuState.TriggerBreak(breakType, exercise).
  MenuState no longer reacts to EventAllSessionsBusy for triggering.
  Exercise selected by ExercisePicker (category, profile, progressive).

  New method:
    TriggerBreak(breakType BreakType, exercise ExerciseConfig)
    - Sets Mode to ModePrompting
    - Stores the selected exercise (no random pick needed)
    - For BreakStandUp: shortened flow (prompt → stand → done, no pump-up)
    - For BreakMicrobreak: shortened flow (prompt → single exercise → done)
    - For BreakFull: existing full flow (prompt → pump-up → countdown → exercise loop)

NEW FIELDS:
  - LastBreakType BreakType — set by TriggerBreak(), read by game loop
    for RecordBreak() after exercise completes

CONFIG RELOAD SAFETY:
  - ExerciseDuration is set per-exercise at TriggerBreak() time from the
    exercise's duration_seconds. Config reload does NOT change the duration
    of an in-progress exercise. The value is snapshotted, not live-read.

UNCHANGED:
  - Cat alert system (reacts to individual events during exercise)
  - Auto-dismiss on EventSuccess/EventError/EventAskUser/EventQuest
  - All exercise flow mechanics (pump-up, countdown, exercising, pause, summary)
  - Tab → Menu → Start Exercise (manual trigger still works, sets
    LastBreakType=BreakFull so RecordBreak works for manual triggers too)
  - ExerciseLog persistence
```

---

## Integration: Game Loop Changes

```go
// Pseudocode — main.go game loop with new components

// Before loop:
healthCfg := LoadHealthConfig()
trayStart, trayEnd := trayManager.Init(healthCfg, onReload, onQuit)
trayStart()  // after Raylib window init
defer trayEnd()

// Window starts hidden in live mode
rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagWindowResizable)

// Track previous mode for transition detection
prevMode := ModeIdle

// In loop:
for !rl.WindowShouldClose() {
    dt := rl.GetFrameTime()
    now := time.Now()

    // 1. Drain events (unchanged — cat alerts still flow through)
    drain: for { select { case event := <-events: ... } }

    // 2. Update activity tracker
    activityTracker.Update(dt, statusSynthesizer.Snapshot())

    // 3. Reset daily state on midnight rollover
    if activityTracker.DayChanged() {
        exercisePicker.ResetDaily()
    }

    // 4. Check scheduler (only when idle AND no break in progress)
    //    BreakInProgress in the snapshot prevents double-trigger:
    //    once StartBreak() is called, Evaluate() returns BreakNone
    //    until RecordBreak() or RecordDismiss() clears it.
    snapshot := activityTracker.Snapshot()
    if menuState.Mode == ModeIdle {
        decision := breakScheduler.Evaluate(snapshot, healthCfg, now)
        if decision.Type != BreakNone {
            activityTracker.StartBreak()  // sets BreakInProgress=true FIRST
            exercise := exercisePicker.Pick(decision.Type, healthCfg.Profile)
            notifier.AlertBreak("Time to move!", exercise.BubbleText())
            rl.ShowWindow()
            rl.SetWindowFocused()
            menuState.TriggerBreak(decision.Type, exercise)
        }
    }

    // 5. Detect exercise completion: ModeSummary/ModePrompting → ModeIdle
    //    (covers both: completing exercise AND dismissing prompt)
    if menuState.Mode == ModeIdle && prevMode != ModeIdle {
        if prevMode == ModeSummary {
            // Exercise completed — record the break type
            activityTracker.RecordBreak(menuState.LastBreakType)
        } else if prevMode == ModePrompting || prevMode == ModeIdle {
            // Prompt dismissed — record dismiss for cooldown
            activityTracker.RecordDismiss()
        }
        rl.HideWindow()  // go back to background
    }
    prevMode = menuState.Mode

    // 6. Update tray tooltip
    trayManager.UpdateTooltip(snapshot, exerciseLog)

    // 7. Render (unchanged)
}
```

**Double-trigger prevention:** The `BreakInProgress` flag in `ActivitySnapshot`
is the guard. `StartBreak()` sets it before `TriggerBreak()`, `Evaluate()` checks
it first. Even if `MenuState.Mode` takes a frame to transition, `Evaluate()`
returns `BreakNone` because `BreakInProgress=true`. No notification flood.

**RecordBreak wiring:** The game loop detects mode transitions via `prevMode`.
`ModeSummary → ModeIdle` means exercise completed → `RecordBreak()`.
`ModePrompting → ModeIdle` means prompt dismissed → `RecordDismiss()`.
`MenuState.LastBreakType` is a new field set by `TriggerBreak()`.

### Replay Mode

Replay mode (`cgym replay <file>`) is completely unaffected. No tray, no notifications, no scheduler. The window shows immediately and events play through the existing flow. The new components are only instantiated in live mode (when `sm != nil`).

### Window Lifecycle

```
App start (live mode):
  → Window created with FlagWindowHidden
  → Tray icon appears in menubar
  → User sees only the tray icon

Break triggered:
  → System notification fires (if enabled)
  → rl.ShowWindow() + rl.SetWindowFocused()
  → User sees the pixel-art exercise companion

Exercise complete / dismissed:
  → rl.HideWindow()
  → Back to tray-only

Manual open (Tab from tray? Or tray menu "Open Window"):
  → rl.ShowWindow() + rl.SetWindowFocused()
```

---

## exercises.json Schema (Extended)

```json
[
  {
    "name": "Spinal Twist",
    "anim_row": 7,
    "reps": "8 reps each side",
    "category": "back-relief",
    "intensity": "gentle",
    "duration_seconds": 45,
    "is_microbreak": false
  },
  {
    "name": "Stand Up & Stretch",
    "anim_row": 0,
    "reps": "",
    "category": "stand-up",
    "intensity": "gentle",
    "duration_seconds": 60,
    "is_microbreak": true,
    "bubble_text": "Stand up! Reach for the ceiling, hold 10s."
  },
  {
    "name": "Quick Neck Roll",
    "anim_row": 11,
    "reps": "5 each direction",
    "category": "posture-reset",
    "intensity": "gentle",
    "duration_seconds": 30,
    "is_microbreak": true
  }
]
```

Categories: `back-relief`, `hip-opener`, `posture-reset`, `energy`, `stand-up`

Intensities: `gentle`, `moderate`, `active`

Profile filtering:
- `gentle` → only intensity=gentle exercises
- `moderate` → gentle + moderate
- `active` → all

---

## Assumptions

| Assumption | What invalidates it | Fallback |
|---|---|---|
| Claude Code writes complete JSON lines (`\n`-terminated) | Streaming partial JSON | JSON-aware parser instead of line-based |
| `~/.claude/projects/` is flat (project dirs contain JSONL directly) | Claude adds nesting | Recursive directory watching |
| File paths are stable (not renamed/moved) | Claude renames active files | Detect via inode tracking |
| kqueue handles ~50 directory watches | User has 1000+ projects | Switch to FSEvents API directly |
| fsnotify delivers Write events reliably on macOS | kqueue misses events under load | Polling fallback (5s safety net) |
| fyne.io/systray RunWithExternalLoop coexists with Raylib on macOS | Both fight for main thread | Tray degrades gracefully; window still works |
| gen2brain/beeep works with macOS notification permissions | User denies permission | Notifications disabled; window + tray still work |
| lextoumbourou/idle works on macOS | Library broken or API restricted | Fall back to session-event-based idle estimation |
| Raylib FlagWindowHidden + ShowWindow works on macOS | GLFW hides dock icon permanently | Use FlagWindowMinimized instead |
| os.UserConfigDir() returns writable path | Sandboxed environment | Fall back to ~/.claude-gym/ |

---

## Scenario Walkthroughs

### Scenario 1: Normal microbreak trigger

```
State: User has been coding for 22 minutes. Two Claude sessions active,
       both in ClaudeWorking state for 3 minutes.

1. ActivityTracker.Update() polls StatusSynthesizer:
   ActiveSessions=2, BusySessions=2 → AllSessionsBusy=true
   BusyDuration=3m, WorkingDuration=22m, SittingDuration=22m

2. BreakScheduler.Evaluate(snapshot, config):
   - WorkingDuration (22m) > MicrobreakInterval (20m) ✓
   - AllSessionsBusy=true ✓
   - BusyDuration (3m) > ClaudeBusyThreshold (2m) ✓
   - Not in cooldown ✓
   → returns BreakDecision{Type: BreakMicrobreak, Reason: "22m working"}

3. Game loop: MenuState.Mode == ModeIdle ✓
   → ExercisePicker.Pick(BreakMicrobreak, "gentle")
   → Selects "Quick Neck Roll" (is_microbreak=true, intensity=gentle)
   → Notifier.AlertBreak("Time for a stretch!", "Quick Neck Roll\n5 each direction")
   → rl.ShowWindow(), rl.SetWindowFocused()
   → MenuState.TriggerBreak(BreakMicrobreak, neckRollExercise)

4. User sees notification + window appears with "Time to stretch!" prompt
5. User presses Y → exercise plays → completes → summary → ModeIdle
6. activityTracker.RecordBreak(BreakMicrobreak) → WorkingDuration resets
7. rl.HideWindow() → back to tray only

✓ Each component relied only on its declared inputs
✓ Notification reached user even though window was hidden
✓ WorkingDuration reset prevents re-prompting
```

### Scenario 2: User dismisses, then gets full exercise later

```
State: User dismissed microbreak at 22m. Now at 65m working.

1. At 22m: User presses N on prompt
   → MenuState.dismissPrompt() → ModeIdle
   → Cooldown starts (5m per config)

2. At 25m: Scheduler evaluates
   - WorkingDuration (25m) > MicrobreakInterval (20m) ✓
   - But: in cooldown (22m + 5m = 27m cooldown end) ✗
   → BreakNone

3. At 28m: Cooldown expired
   - WorkingDuration (28m) > MicrobreakInterval (20m) ✓
   - But: one session switched to UserNeeded (user was asked a question)
   - AllSessionsBusy = false ✗
   → BreakNone (don't interrupt while user is needed)

4. At 65m: Both sessions busy again for 3+ minutes
   - WorkingDuration (65m) > FullExerciseInterval (60m) ✓
   - AllSessionsBusy=true, BusyDuration=3m > threshold ✓
   → BreakDecision{Type: BreakFull, Reason: "65m working"}

5. ExercisePicker.Pick(BreakFull, "gentle") → "Spinal Twist"
   → Full exercise flow (pump-up → countdown → exercise loop)

✓ Cooldown respected
✓ Didn't interrupt when user was needed at keyboard
✓ Full exercise triggered at the right interval
✓ Escalated from micro to full naturally
```

### Scenario 3: Max sitting override

```
State: User has been sitting 92 minutes. Did a microbreak at 20m and 40m
       but nothing since. Currently in cooldown (dismissed at 88m).

1. ActivityTracker: SittingDuration=92m, WorkingDuration=52m

2. BreakScheduler.Evaluate():
   - SittingDuration (92m) > MaxSittingMinutes (90m) ✓
   - AllSessionsBusy=true, BusyDuration > threshold ✓
   - In cooldown? Yes, but BreakStandUp overrides cooldown
   → BreakDecision{Type: BreakStandUp, Reason: "92m sitting"}

3. ExercisePicker.Pick(BreakStandUp, "gentle")
   → Always returns "Stand Up & Stretch" from stand-up category

4. Notification: "Time to stand up! You've been sitting for 92 minutes."
   → Window shows simplified stand-up prompt (no pump-up animation)

✓ Health override bypassed cooldown
✓ Stand-up is a separate, lighter flow
✓ SittingDuration tracked independently from WorkingDuration
```

### Scenario 4: Platform degradation

```
State: Running on Linux where idle detection isn't available and
       notification permission was denied.

1. IdleDetector.Available() → false
   → ActivityTracker falls back to session-event-based estimation

2. Notifier.AlertBreak() → logs warning, returns error
   → Notification doesn't show, but...
   → rl.ShowWindow() + rl.SetWindowFocused() still happen
   → User sees the window come to foreground with the prompt

3. TrayManager.Init() succeeds (Linux DBus/AppIndicator)
   → Tray icon shows, tooltip updates

✓ No crash from missing platform features
✓ Core functionality still works (window prompt)
✓ Degradation is logged, not silent
```

### Scenario 5: Replay mode unaffected

```
State: User runs `cgym replay conversation.jsonl`

1. main() detects "replay" subcommand
   → Creates ReplayWatcher (existing code)
   → sm = nil, statusSynthesizer = nil
   → No ActivityTracker, BreakScheduler, TrayManager, or Notifier created

2. Window shows immediately (not hidden)
3. Events play through MenuState.HandleEvent() as before
4. No tray, no notifications, no scheduling

✓ Replay mode completely isolated from new features
✓ Zero new dependencies in replay path
```

### Scenario 6: Config reload from tray

```
State: User edits config.json to change profile from "gentle" to "moderate"
       and clicks "Reload Config" in tray menu.

1. TrayManager triggers onReload callback
2. main.go re-reads HealthConfig from disk
3. Config propagated to:
   - ExercisePicker (new profile filter)
   - BreakScheduler (new intervals if changed)
   - Notifier (new sound_enabled flag if changed)
   - TrayManager (updates profile checkmark in menu)
4. slog.Info("config reloaded", "profile", "moderate")

✓ No restart needed
✓ Profile change takes effect on next exercise pick
✓ Interval changes take effect on next scheduler evaluation
```

---

## Challenges and Gotchas

### systray + Raylib main thread (macOS)

Both systray (Cocoa) and Raylib (GLFW) need the main thread on macOS. The `RunWithExternalLoop` approach doesn't block — it returns `start`/`end` functions. The sequence matters: init Raylib first (it claims the main thread via GLFW), then call `systray start()`. If this fails, the tray degrades but the window still works.

### Hidden window and game loop

When the Raylib window is hidden, the game loop still runs at 60fps. This is
fine for CPU (minimal rendering when hidden), but we should verify that
`rl.BeginDrawing()`/`rl.EndDrawing()` don't waste GPU cycles when the window
isn't visible. If they do, gate rendering behind a `windowVisible` flag and
reduce FPS to 10 when hidden (enough for polling activity + tray updates).

### runDormancySweep must update StatusSynthesizer (existing bug)

`SessionManager.runDormancySweep()` calls `CheckDormancy()` on all sessions and `evaluateAggregate()`, but does NOT call `sm.Status.Update()`. This means `StatusSynthesizer.Snapshot()` never reflects dormancy changes from the sweep — `ActiveSessions` and `BusySessions` remain stale until the next file change event. `ActivityTracker` inherits this staleness.

**Fix (required before shipping):** `runDormancySweep()` must call `sm.Status.Update(sm.sessions, Event{})` after updating dormancy state, so the synthesizer reflects sessions that went dormant. Use an empty event (activity stays as-is, only session counts update).

### Cooldown ownership shift (resolved)

Cooldown moves from MenuState to the ActivityTracker/BreakScheduler pair.
`ActivityTracker.RecordDismiss()` records `LastDismissTime`. `BreakScheduler.Evaluate()`
checks `now - snapshot.LastDismissTime > CooldownAfterDismiss`. The game loop
detects `ModePrompting → ModeIdle` transitions and calls `RecordDismiss()`.
MenuState's `LastDismissTime` field becomes unused in live mode (kept for
replay compatibility).

### Standing desk "stand up" reminders

BreakStandUp is a lighter flow than BreakFull. The current MenuState flow
(PumpUp → Countdown → Exercise) is overkill for "just stand up."
`TriggerBreak(BreakStandUp, ...)` skips pump-up and goes directly to the
exercise display with the stand-up bubble text. Auto-completes after
`duration_seconds` (typically 60s). `RecordBreak(BreakStandUp)` resets
BOTH `SittingDuration` and `WorkingDuration` — the user physically stood up,
so the sitting timer restarts from zero. Without this reset, the health
override (which bypasses cooldown) would re-trigger immediately.

### Exercise data migration

Adding new fields to exercises.json must be backward-compatible. `json.Unmarshal` into a struct with default tags handles this — missing fields get Go zero values. We set sensible defaults post-unmarshal (category="" → "energy", intensity="" → "moderate", duration_seconds=0 → 45).

### FSEvents coalescing is a non-issue if DeltaReader is correct

Multiple rapid writes → one notification. DeltaReader reads ALL bytes since lastPos regardless. The only requirement: DeltaReader must not assume "one call = one new line."

### Partial writes need careful buffering

If the OS flushes mid-JSON-line, DeltaReader sees bytes without a trailing `\n`. These must be buffered. On the next ReadNew(), the buffer is prepended to new bytes, and we split on `\n` again. The 10MB safety limit prevents unbounded buffer growth from a corrupted file.

### Aggregate trigger timing

The aggregate check must run after EVERY session state change, not just the transitioning session. Scenario: Session A transitions to ClaudeWorking while Session B was already ClaudeWorking → trigger fires. The check is: iterate all non-dormant sessions, if none are UserNeeded and at least one is ClaudeWorking → emit.

### Dormancy timeout vs long-running commands

Claude running a 10-minute build produces no JSONL events. The session shouldn't go dormant. But the JSONL already contains the tool_use event (e.g., Bash with a long command) — the session is in ClaudeWorking state. It only goes Dormant after 30 minutes of *zero* events, which covers abandoned sessions, not long builds.

### New subdirectories appearing

When a user opens Claude Code in a new project for the first time, `~/.claude/projects/` gets a new subdirectory. DirWatcher must detect this (fsnotify Create event on the parent dir) and add a watch for the new subdir. Otherwise, that project's conversations are invisible.

---

## Dependencies

| Library | Purpose | Platforms | Notes |
|---|---|---|---|
| `fyne.io/systray` | Menubar/system tray | macOS, Windows, Linux | Requires CGO (already required for Raylib) |
| `gen2brain/beeep` | System notifications + sound | macOS, Windows, Linux | Same author as raylib-go |
| `lextoumbourou/idle` | Keyboard/mouse idle detection | macOS, Windows | Linux incomplete; fallback to session-based |
| `github.com/fsnotify/fsnotify` | File watching | All | Already a dependency |
| `github.com/gen2brain/raylib-go` | Game window + audio | All | Already a dependency |

---

## Parked (Tier 4) — see tasks/todo.md

- Daily streak / gentle accountability
- Back pain score / comfort tracker
- "I'm hurting right now" button (immediate relief routine)
- Correlation analytics (exercise frequency vs pain score)
