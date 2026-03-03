# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build Commands

```bash
go build -o cgym .              # Build binary for current platform
./cgym                          # Watch ALL Claude Code sessions across all projects
./cgym -v                       # Watch with verbose debug logging
./cgym replay <jsonl-file>      # Replay a single conversation JSONL file

# Studio mode - asset development with hot reload (not included in release)
go build -tags debug -o cgym . && ./cgym studio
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

### Game Loop & UI

**main.go** - Entry point with CLI parsing (`replay`, `studio` subcommands, or default all-session mode). Contains the game loop with drain-all-events pattern, status polling, and deferred `SessionManager.Start()`.

**menu.go** - State machine for exercise flow: Idle → Menu → Prompting → PumpUp → Exercising → StopConfirm → Summary. Triggers on `EventAllSessionsBusy` (all sessions busy = user is free). Exercise mode is fully isolated — no external events can interrupt it.

**exercises.go** - Exercise config loader. Reads `exercises.json` for exercise definitions (name, animation row, reps, bubble text).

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
4. Aggregate trigger: if ALL non-dormant sessions are ClaudeWorking (edge-triggered), emit `EventAllSessionsBusy`
5. Game loop drains channel, `MenuState.HandleEvent()` triggers exercise prompt on `EventAllSessionsBusy`
6. User accepts → PumpUp animation → Exercise loop (Tab to advance, Esc → Enter to stop)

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

---

## Jumpstart

**Updated:** 2026-03-03

### What This Project Does

Claude Gym watches ALL Claude Code JSONL conversation logs across every project simultaneously. When every active session has Claude working (the user is genuinely free), it prompts desk exercises. A pixel-art developer character lives in a home office biome and animates through exercise sequences. Distributed as an npm package that downloads pre-built Go binaries.

### System Mental Model

A unidirectional pipeline: **DirWatcher** (fsnotify on `~/.claude/projects/`) → **SessionManager** (per-session trackers + aggregate trigger) → **Game Loop** (drain events, poll status, render). The SessionManager runs a single goroutine that owns all session state. Only 8 actionable event types reach the game loop channel; noisy events are absorbed by **StatusSynthesizer** which the game loop polls each frame for activity snapshots. Exercise prompts trigger on `EventAllSessionsBusy` — an edge-triggered signal meaning all non-dormant sessions have Claude working.

### Module Map

| Folder | What it owns | CLAUDE.md |
|--------|-------------|-----------|
| `*.go` (root) | Main game loop, all runtime subsystems | Root |
| `assets/developer/` | Spritesheet PNG used at runtime | No |
| `cmd/devsprite/` | Python pipeline that generates the spritesheet | Yes |
| `cmd/readme_art/` | Python script generating README hero art | No |
| `scripts/` | npm postinstall — downloads release binary | No |
| `bin/` | Pre-built binaries bundled in npm package | No |
| `tasks/` | Sprint artifacts for multi-session watcher feature | No |
| `tools/design-viewer/` | Standalone HTML design doc viewer tool | Yes |

### Directory Structure

```
claude-gym/
├── *.go               # All runtime Go code (single package main)
├── exercises.json     # Exercise definitions loaded at startup
├── config.json        # Display settings (scale, fullscreen, debug)
├── assets/            # Pixel-art spritesheet (generated, not edited by hand)
├── cmd/
│   ├── devsprite/     # Sprite generation pipeline (Python)
│   └── readme_art/    # README hero image generation (Python)
├── scripts/           # npm postinstall script
├── bin/               # Bundled binaries for npm distribution
├── tasks/             # Sprint tracking (context, decisions, progress)
└── tools/
    └── design-viewer/ # Standalone architecture doc viewer
```
