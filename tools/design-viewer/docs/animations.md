---
component: AnimationSystem
source: animations.go
type: state-machine
---

# AnimationSystem

Manages character animation playback. Tracks current animation type, frame, timing. Supports queueing, looping, callbacks on completion.

## Animation types

Each type corresponds to a row in exercise_spritesheet.png (32x32 frames). Coffee and Wondering are idle states. Wave is for prompting. PumpUp precedes exercises. ChairDips through ReverseLunges are actual exercises.

## Update

When not paused, accumulates deltaTime into Timer. When Timer >= frameDuration (~12 FPS), advances Frame. On frame overflow, calls [onAnimationComplete](#onanimationcomplete).

## onAnimationComplete

If queue has pending animations, pops first, resets frame. If loopMode enabled, wraps frame to 0. Otherwise fires onComplete callback if set (for pump-up â†' countdown transition), then advances to idle sequence.

## advanceIdleSequence

Random pick: 20% coffee, 80% wondering. Resets frame and timer.

## StartIdleSequence

Forces idle animation (same random distribution), clears queue and callback, disables loop mode.

## SetLoopMode

Enables/disables looping. When true, animations wrap instead of returning to idle. Used during exercise playback.

## SetOnComplete

Registers callback for non-looping animation end. Callback fired before idle transition. Clear after firing.

## SetAnimation

Directly sets current animation, resets frame/timer/queue/callback. Used when menu transitions modes.

## GetState

Returns AnimationState struct for renderer to draw current row/frame.
