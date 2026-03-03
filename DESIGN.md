# DESIGN.md — Claude Gym

## System Architecture

Claude Gym is a pixel-art exercise companion for Claude Code users. Three subsystems communicate in one direction:

```
Filesystem → Watcher Layer → Game Loop (MenuState + AnimationSystem + Renderer)
```

The **watcher layer** detects pause events from Claude Code's JSONL conversation logs. The **menu state machine** decides whether to trigger an exercise prompt. The **renderer** draws the character, biome, and UI overlays. Raylib's game loop ties them together at 60fps.

### Component Map

```
┌─────────────────────────────────────────────────────────────┐
│                        Game Loop (main.go)                   │
│                                                              │
│  ┌──────────────┐  ┌──────────────┐  ┌────────────────────┐ │
│  │  MenuState    │  │ AnimationSys │  │    Renderer        │ │
│  │  (menu.go)    │  │ (animations) │  │ (renderer*.go)     │ │
│  │              ◄───┤              │  │ (biome_office.go)  │ │
│  │  Exercise     │  │  Sprite      │  │                    │ │
│  │  flow FSM     │  │  frames      │  │  Draws everything  │ │
│  └──────┬───────┘  └──────────────┘  └────────────────────┘ │
│         │ reads Events                                       │
│         │                                                    │
├─────────┼────────────────────────────────────────────────────┤
│         ▼                                                    │
│  ┌──────────────────────────────────────────────────────┐    │
│  │              Watcher Layer                            │    │
│  │                                                       │    │
│  │  Live mode:  SessionManager → SessionTracker(s)       │    │
│  │              → DirWatcher (fsnotify)                   │    │
│  │                                                       │    │
│  │  Replay mode: ReplayWatcher (reads file sequentially) │    │
│  │                                                       │    │
│  │  Both share: SessionParseState (JSONL parsing logic)  │    │
│  └──────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────┘
```

### Why These Boundaries

**Watcher ↔ Game Loop boundary:** The `chan Event` channel. The game loop never touches files. The watcher never touches Raylib. Events are the only contract. This means the watcher can be completely replaced (polling → fsnotify → something else) without touching any rendering code.

**SessionManager ↔ SessionTracker boundary:** SessionManager owns the *collection* of sessions and the aggregate trigger. SessionTracker owns one file's reading, parsing, and state. A SessionTracker doesn't know other sessions exist. This means adding/removing sessions is SessionManager's concern alone.

**DirWatcher ↔ SessionManager boundary:** DirWatcher knows about filesystems. SessionManager knows about sessions. DirWatcher emits file paths; SessionManager decides what to do with them (create tracker? notify existing tracker?).

**Parsing ↔ State boundary:** `SessionParseState` methods parse JSONL lines into Events. `SessionState` tracks which phase a session is in. Parsing doesn't know about state machines. State machines don't know about JSON. This split enables: parsing is reused between live and replay mode.

---

## Component Contracts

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
  - Removes trackers when DirWatcher reports file deletion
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
  - Option C: sessions active before cgym starts are invisible until their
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

### MenuState changes (`menu.go`)

```
CHANGE: Exercise trigger

BEFORE:
  Triggers on: EventPlanStart, EventPermissionEscalation,
               EventSpawnAgent, EventPlanApproved,
               ConsecutiveToolCalls >= StreakThreshold

AFTER:
  Triggers on: EventAllSessionsBusy
  (single event replaces all previous trigger heuristics)

UNCHANGED:
  - Cat alert system (reacts to individual events during exercise)
  - Auto-dismiss on EventSuccess/EventError/EventAskUser/EventQuest
  - Cooldown after dismiss
  - All exercise flow (menu, prompting, pump-up, countdown, exercising,
    pause, summary, log)
```

---

## Assumptions

| Assumption | What invalidates it | Fallback |
|---|---|---|
| Claude Code writes complete JSON lines (`\n`-terminated) | Streaming partial JSON | JSON-aware parser instead of line-based |
| `~/.claude/projects/` is flat (project dirs contain JSONL directly) | Claude adds nesting | Recursive directory watching |
| File paths are stable (not renamed/moved) | Claude renames active files | Detect via inode tracking |
| kqueue handles ~50 directory watches | User has 1000+ projects | Switch to FSEvents API directly |
| fsnotify delivers Write events reliably on macOS | kqueue misses events under load | Polling fallback (5s safety net) |

---

## Challenges and Gotchas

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
