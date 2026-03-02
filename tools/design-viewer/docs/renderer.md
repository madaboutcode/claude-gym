---
component: Renderer
source: renderer.go, renderer_claude.go, renderer_ui.go, biome_office.go
type: renderer
---

# Renderer

Owns all drawing operations. Loads sprite sheet, renders biome background, character sprites, UI overlays. Maintains aspect ratio in resizable window via render texture.

## NewRenderer

Loads config (scale, fullscreen, debug). Attempts to load exercise_spritesheet.png from assets/developer/. Searches exe directory first (npm install), then cwd (development). Sets hasSprites flag, falls back to placeholder graphics if missing.

## Draw

Calls [drawBackground](#drawbackground), [drawClaude](renderer_claude.md#drawclaude), then mode-specific UI from [renderer_ui.go](#ui-overlays). Syncs CatAlert state from MenuState each frame. In debug mode, draws animation name, frame number, FPS overlay.

## drawBackground

Sets ClaudeOffsetX to 0, calls [drawBiomeOffice](biome_office.md#drawbiomeoffice).

## drawBiomeOffice

Draws layered office scene: ceiling, walls with bookshelf, window with drifting clouds, dual monitors with scrolling code, desk with keyboard/mug/plant, office chair, sleeping/jumping cat, hardwood floor. Uses biomeTimer for cloud drift and code scroll animations.

Cat rendering checks CatAlert + CatPaused flags. Alert triggers jump animation, banner text appears above cat. Paused overrides alert (cat sleeps during paused exercise).

## drawClaude

If hasSprites, calculates source rect from CurrentAnim row and Frame column (32x32 cells). Draws scaled 2x at position (64 + ClaudeOffsetX, 108). Otherwise calls [drawPlaceholderClaude](#drawplaceholderclaude) with colored rectangles.

## drawPlaceholderClaude

Fallback when no sprites loaded. Draws head and body as simple shapes, changes color by animation type for debugging.

## UI overlays

ModeIdle: [DrawIdleHint] shows "Tab for menu" prompt.

ModeMenu: [DrawMenu] renders overlay with options, highlights selected item.

ModePrompting: [DrawPromptBubble] shows "Time to exercise!" speech bubble above character.

ModePumpUp: [DrawSpeechBubble] displays "Let's start!" or "Next exercise!".

ModeCountdown: [DrawCountdown] shows large centered number (3, 2, 1).

ModeExercising: [DrawSpeechBubble] with exercise name/reps, [DrawExerciseHint] shows Tab/Esc controls.

ModePaused: [DrawPauseBanner] centered "PAUSED" overlay.

ModeSummary: [DrawExerciseSummary] lists completed exercises with durations.

ModeExerciseLog: [DrawExerciseLog] renders tabbed log view (Today/Week/Stats/Clear).

## getScaledDestRect

Calculates destination rectangle that maintains 320x200 aspect ratio within current window size. Centers the content, used when drawing render texture to screen.
