# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build Commands

```bash
./build.sh                      # Build to bin/cgym-bin (matches npm wrapper)
./build.sh release              # Cross-compile for release (current platform)
bin/cgym                        # Run via npm wrapper
./bin/cgym-bin                  # Run binary directly
./bin/cgym-bin -v               # Watch with verbose debug logging
./bin/cgym-bin replay <file>    # Replay a single conversation JSONL file

# Studio mode - asset development with hot reload (not included in release)
go build -tags debug -o bin/cgym-bin . && ./bin/cgym-bin studio
```

## Build Requirements

- **CGO_ENABLED=1** (Raylib needs C bindings)
- **Linux deps**: libgl1-mesa-dev, libxi-dev, libxcursor-dev, libxrandr-dev, libxinerama-dev, libxxf86vm-dev, libwayland-dev, libxkbcommon-dev

## Architecture

Claude Gym is an exercise reminder companion for Claude Code users. It watches ALL Claude Code JSONL conversation logs across all projects simultaneously, triggering exercise prompts when every active session has Claude working (user is genuinely free). Features a pixel-art developer character in a home office biome.

### Multi-Session Watcher Pipeline

Three components form a unidirectional pipeline: **DirWatcher** → **SessionManager** → **Game Loop**.

**dir_watcher.go** - fsnotify wrapper watching `~/.claude/projects/` and all subdirectories. Emits file paths on a channel when `*.jsonl` files are created or written. Dynamically adds watches for new project directories.

**session.go** - Three composable pieces per session:
- `DeltaReader` — incremental file reader (open-read-close per call, no held fds). Live sessions use `NewDeltaReaderAtEnd` to skip history.
- `SessionState` — three-state machine: `ClaudeWorking` / `UserNeeded` / `Dormant` (30min timeout). Pure logic, no I/O.
- `SessionTracker` — composes DeltaReader + `SessionParseState` + SessionState into a per-file unit. `ProcessChanges()` reads new lines, parses events, updates state.

**session_manager.go** - Owns the session map and aggregate trigger. Single goroutine reads from DirWatcher, dispatches to SessionTrackers, updates `StatusSynthesizer`, forwards only actionable events through channel (8 types). Edge-triggered `EventAllSessionsBusy` fires on false→true transition (all non-dormant sessions in ClaudeWorking).

**status_synthesizer.go** - Thread-safe snapshot of multi-session state (`ClaudeActivity`, active/busy counts). Written by SessionManager goroutine, polled by game loop each frame via `Snapshot()`. Absorbs noisy events so the channel stays small.

**watcher.go** - Contains `SessionParseState` (JSONL parsing logic, event classification) and `ReplayWatcher` (replay-only, used by `cgym replay`). Live watching uses SessionManager instead.

### Health Companion Layer

Smart break scheduling that replaces the simple "all sessions busy" trigger with activity-aware decisions.

**health_config.go** - HealthConfig struct at `os.UserConfigDir()/claude-gym/config.json`. Profile (gentle/moderate/active), break intervals, cooldown, notification toggles. Separate from display `config.json`.

**activity_tracker.go** - Composes IdleDetector + StatusSynthesizer into sitting/working/busy duration tracking. Produces `ActivitySnapshot` each frame. Detects midnight rollover for daily resets.

**break_scheduler.go** - Pure function `EvaluateBreak(snapshot, cfg, now) → BreakDecision`. No state. Priority: StandUp > Full > Microbreak. Respects cooldown after dismiss (StandUp overrides cooldown).

**exercise_picker.go** - Category-aware progressive selection. Filters by break type (microbreak, stand-up, full), intensity (profile-gated), avoids repeats. Fallback to hardcoded exercise on empty list.

**break_types.go** - BreakType enum (None/Microbreak/Full/StandUp), BreakDecision, ActivitySnapshot. Pure value types used by tracker, scheduler, and picker.

**idle_detector.go** - IdleDetector interface + stub. Platform impl uses `lextoumbourou/idle` library. Stub returns (0, false). ActivityTracker works with either.

**notifier.go** - System notifications via `beeep`. AlertBreak (notification + sound) and NotifyBreak. Config-gated: no-op when disabled. Sound-disabled downgrades Alert to Notify.

**tray_manager.go** - Menubar tray icon via `fyne.io/systray`. Profile submenu with checkmarks, Reload Config, Quit. UpdateTooltip shows session/exercise state. Uses `RunWithExternalLoop` for Raylib coexistence.

### Game Loop & UI

**main.go** - Entry point with CLI parsing (`replay`, `studio` subcommands, or default all-session mode). Contains the game loop with drain-all-events pattern, status polling, and deferred `SessionManager.Start()`. In live mode: window starts hidden, health companion components wired (ActivityTracker → BreakScheduler → ExercisePicker → TriggerBreak), mode transitions show/hide window. Replay mode: no tray, no scheduling, window visible immediately.

**menu.go** - State machine for exercise flow: Idle → Menu → Prompting → PumpUp → Exercising → StopConfirm → Summary. `TriggerBreak(breakType, exercise)` is the scheduler's entry point. Stand-up breaks skip pump-up. Manual Tab→Menu→Start still works (sets LastBreakType=BreakFull). Exercise mode is fully isolated — no external events can interrupt it.

**exercises.go** - Exercise config loader. Reads `exercises.json` for exercise definitions (name, animation row, reps, bubble text, category, intensity, duration, microbreak flag).

**animations.go** - Animation state machine managing animation types: Idle, CoffeeSip, Wave, PumpUp, ChairDips, ArmCircles. Each has frame timing, loop mode, and optional completion callbacks.

### Renderer Architecture

**renderer.go** - Core renderer struct, initialization, and main Draw loop. Loads `assets/developer/exercise_spritesheet.png`. The `ClaudeOffsetX` field allows biomes to shift the character horizontally.

**renderer_claude.go** - Character sprite drawing: `drawClaude` (sprite sheet rendering with offset support), `drawPlaceholderClaude` (fallback when no sprites loaded).

**renderer_ui.go** - UI overlays: idle hint, menu overlay, exercise prompt bubble, speech bubbles, stop confirmation banner, exercise summary screen.

**biome_office.go** - Home office background: ceiling, wall, bookshelf, window with drifting clouds, dual monitors with scrolling code, desk with keyboard/mug/plant, office chair, sleeping cat, hardwood floor.

### Studio Mode (debug build only)

**studio.go** - Development environment for testing animations. Animation picker, pause/play, frame stepping, speed control.

**hot_reload.go** - Watches `assets/` directory. Auto-reloads textures when PNG files change.

**studio_stub.go** - Empty stub for non-debug builds.

### Sprite Generation

**cmd/devsprite/** - Python scripts that generate the exercise spritesheet:
- `generate.py` - Base developer character (32x32)
- `generate_exercises.py` - Exercise animation spritesheet

### Event Flow (Live Mode)

1. DirWatcher detects `*.jsonl` write via fsnotify → sends file path to SessionManager
2. SessionManager dispatches to SessionTracker → reads new lines, parses events, updates session state
3. StatusSynthesizer absorbs all events for activity snapshot; only 8 actionable event types forwarded through channel
4. Game loop drains channel events, updates ActivityTracker each frame
5. BreakScheduler evaluates ActivitySnapshot (only when ModeIdle): sitting/working duration → break decision
6. On break decision: StartBreak → Pick exercise → AlertBreak notification → ShowWindow → TriggerBreak
7. User accepts → PumpUp animation (or straight to exercise for stand-up) → Exercise loop
8. Exercise complete → RecordBreak → HideWindow. Dismissed → RecordDismiss → HideWindow + cooldown

## Key Constants

- Screen: 320x200 pixels
- Character: 32x32 pixel frames, scaled 2x
- Window: resizable, maintains aspect ratio

## Studio Mode Controls

```bash
go build -tags debug -o cgym . && ./cgym studio
```

| Key | Action |
|-----|--------|
| `Space` | Pause/play |
| `< >` (or `,` `.`) | Step frame back/forward (when paused) |
| `- +` | Speed down/up (0.125x to 4x) |
| `A` | Open animation picker |
| `R` | Force reload all textures |
| `H` | Toggle help |

## Distribution

npm package (`claude-gym`) with postinstall script (`scripts/install.js`) that downloads pre-built binaries from GitHub releases.

## Unit Testing

**Before writing any tests, agents MUST read the `/writing-unit-tests` skill** (`~/.claude/skills/writing-unit-tests/skill.md`). Non-negotiable.

Key principles enforced in this repo:
- **Test uncertainty, not certainty.** If you're confident code works, don't test it.
- **No stats padding.** Existing tests passing does NOT prove new features work. Every feature needs a test that exercises the new code path and would fail if the implementation were removed.
- **Mock at boundaries only.** Use real temp files, real structs. Don't mock your own code.
- **Delete bad tests.** A small suite of valuable tests beats a large suite of worthless ones.

```bash
go test ./... -v          # Run all tests
go test ./... -run TestX  # Run specific test
```

## Important Notes

- The office biome sets `ClaudeOffsetX = 20` to shift the character right so dual monitors are visible
- Exercise mode is completely isolated — no watcher events can interrupt it, only Esc → Enter stops it
- `config.json` holds display settings (scale, fullscreen, debug)
- Health config lives at `os.UserConfigDir()/claude-gym/config.json` — separate from display config
- In live mode, window starts hidden (tray-only). ShowWindow on break trigger, HideWindow after exercise/dismiss
- Replay mode: no tray, no scheduling, window visible immediately
- `BreakScheduler` only evaluates when `MenuState.Mode == ModeIdle` — can't interrupt manual menu
- `onQuit` from tray uses `atomic.Bool` — never call Raylib/GLFW from non-main thread

---

## Jumpstart

**Updated:** 2026-03-03

### What This Project Does

Claude Gym watches ALL Claude Code JSONL conversation logs across every project simultaneously. It tracks how long you've been sitting and working, and when every active session has Claude working (you're genuinely free), it prompts smart break exercises — microbreaks, full exercises, or stand-up breaks based on your activity. A pixel-art developer character lives in a home office biome and animates through exercise sequences. Lives in the menubar tray, window appears only when it's exercise time. Distributed as an npm package that downloads pre-built Go binaries.

### System Mental Model

Two layers: **Watcher Pipeline** and **Health Companion**.

**Watcher Pipeline:** DirWatcher (fsnotify on `~/.claude/projects/`) → SessionManager (per-session trackers + aggregate trigger) → StatusSynthesizer (thread-safe activity snapshot). Single goroutine owns all session state.

**Health Companion:** ActivityTracker (polls StatusSynthesizer + IdleDetector → sitting/working/busy durations) → BreakScheduler (pure function: snapshot + config → break decision) → ExercisePicker (category/intensity/profile-aware selection) → MenuState.TriggerBreak (show window, prompt exercise). Tray icon lives in menubar; window hidden until break time, hidden again after exercise or dismiss.

### Module Map

| Folder | What it owns | CLAUDE.md |
|--------|-------------|-----------|
| `*.go` (root) | Main game loop, watcher pipeline, health companion, renderer | Root |
| `assets/developer/` | Spritesheet PNG used at runtime | No |
| `cmd/devsprite/` | Python pipeline that generates the spritesheet | Yes |
| `cmd/tray_poc/` | Systray + Raylib coexistence proof-of-concept | No |
| `cmd/readme_art/` | Python script generating README hero art | No |
| `scripts/` | npm postinstall — downloads release binary | No |
| `bin/` | Pre-built binaries bundled in npm package | No |
| `tasks/` | Sprint artifacts (objectives, decisions, progress, QA plans) | No |
| `tools/design-viewer/` | Standalone HTML design doc viewer tool | Yes |

### Directory Structure

```
claude-gym/
├── *.go               # All runtime Go code (single package main)
├── exercises.json     # Exercise definitions (categories, intensity, microbreaks)
├── config.json        # Display settings (scale, fullscreen, debug)
├── DESIGN.md          # Component contracts and architecture design
├── assets/            # Pixel-art spritesheet (generated, not edited by hand)
├── cmd/
│   ├── devsprite/     # Sprite generation pipeline (Python)
│   ├── tray_poc/      # Systray+Raylib coexistence PoC
│   └── readme_art/    # README hero image generation (Python)
├── scripts/           # npm postinstall script
├── bin/               # Bundled binaries for npm distribution
├── tasks/             # Sprint tracking (context, decisions, progress)
└── tools/
    └── design-viewer/ # Standalone architecture doc viewer
```
