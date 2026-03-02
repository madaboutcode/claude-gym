---
component: Claude Gym
source: main.go
type: walkthrough
---

# Claude Gym Walkthrough

Claude Gym is an exercise reminder companion for Claude Code users. It watches JSONL conversation logs and prompts the user to do exercises during natural pause points in their workflow.

## Starting up

User runs `cgym` or `cgym watch [dir]`. [Watcher.FindProjectConversation](watcher.md#findprojectconversation) converts the path to Claude's encoded format and finds the newest `.jsonl` file in `~/.claude/projects/[encoded-path]/`. [Watcher.StartLive](watcher.md#startlive) tails the file from the end, parsing new lines as they arrive.

[main.main](main.md#main) initializes Raylib window (320x200 pixels, scaled to fit screen), loads the sprite sheet, creates all systems ([Renderer](renderer.md#renderer), [AnimationSystem](animations.md#animationsystem), [MenuState](menu.md#menustate)), then enters the game loop.

## The game loop

Every frame:

- Drain events from [Watcher.Events](watcher.md#watcher) channel (non-blocking)
- [MenuState.HandleEvent](menu.md#handleevent) processes watcher events for auto-prompting
- [MenuState.HandleInput](menu.md#handleinput) handles keyboard input per mode
- [AnimationSystem.Update](animations.md#update) advances animation frames
- [Renderer.Draw](renderer.md#draw) renders biome + character + UI overlays

## Event flow

[Watcher.tailFile](watcher.md#tailfile) detects new lines in the JSONL, parses them via [parseLine](watcher.md#parseline), emits typed `Event{Type, Details, ...}` through a channel. Events include tool use (reading, writing, bash), agent spawns, plan modes, permission escalations, turn completions.

[MenuState.HandleEvent](menu.md#handleevent) checks for trigger events (`plan_start`, `permission_escalation`, `spawn_agent`, `plan_approved`) when idle. Respects cooldown after dismiss. If triggered, switches to prompting mode and starts wave animation.

## Exercise flow

User accepts prompt (Y/Enter) â†' [MenuState.startPumpUp](menu.md#startpumpup) sets pump-up animation with completion callback â†' callback fires [startCountdown](menu.md#startcountdown) (3-2-1) â†' [startExercise](menu.md#startexercise) begins looping exercise animation.

During exercise: Tab advances to next exercise, Esc pauses (Enters stop confirmation). Esc+Enter finishes round and shows summary. User can also reach summary via menu (Tab from idle).

Exercise mode is isolated â€" no watcher events interrupt it. Cat alert notification appears when Claude needs user attention (turn complete or ask_user event).

## Rendering

[Renderer.Draw](renderer.md#draw) calls [drawBiomeOffice](biome.md#drawbiomeoffice) (ceiling, walls, bookshelf, window with clouds, dual monitors with scrolling code, desk, chair, cat, floor), then [drawClaude](renderer.md#drawclaude) renders the sprite at current animation row/frame. UI overlays drawn last based on [MenuState.Mode](menu.md#appmode).

The office biome sets `ClaudeOffsetX = 20` to shift the character right so dual monitors remain visible behind.
