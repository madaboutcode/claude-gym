---
component: main
source: main.go
type: entry-point
---

# main

Entry point with CLI parsing and game loop. Initializes all systems, runs the main render loop until window close.

## printUsage

Displays usage text for cgym commands (watch, replay, studio) and options (-s speed, -h help).

## main

Parses os.Args to determine mode. No args â†' find current dir conversation + live watch. `watch [dir]` â†' explicit directory. `replay <file>` â†' play through existing JSONL with optional speed flag. `studio` â†' animation development environment (debug builds only).

On error from watcher setup, prints to stderr and exits. On success, prints watching path.

Initializes Raylib window at 640x400 (320x200 * scale factor), sets resizable flag, disables Esc as exit key (reserved for menu navigation), targets 60 FPS.

Creates render texture at native resolution (320x200) for aspect-ratio-preserving scaling. Loads config.json, creates Renderer, AnimationSystem, AppState. Loads exercises.json (tries asset path then cwd, falls back to defaults on error). Creates MenuState with exercises, loads exercise log.

Enters game loop: processes watcher events (non-blocking channel read), handles menu input, updates all systems (animations, app state, menu, renderer timer), syncs cat alert flags, renders to texture then draws scaled to window. Loop continues until WindowShouldClose (Alt+F4 or similar).

## AppState

Tracks IsActive and LastActivityTime. Update increments timer, deactivates after 60s idle. HandleEvent resets on non-idle events.

## getScaledDestRect

Delegates to renderer helper for calculating centered, aspect-preserving destination rectangle.
