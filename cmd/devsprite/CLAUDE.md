# cmd/devsprite — Sprite Generation

**Updated:** 2026-03-02

## What This Module Does

This is the offline pipeline that generates `assets/developer/exercise_spritesheet.png` — the pixel-art character sheet used by the runtime. It's Python, not Go. You run it when adding new animations or changing the character's look, then commit the PNG output.

The pipeline is two scripts: one draws the base character, the other composes it into exercise animation rows. Assets here mirror the output location (`assets/developer/`).

## Entry Points

| Task | File | What to look for |
|------|------|-----------------|
| Add/modify a base character frame | `generate.py` | Drawing calls that build the 32x32 character |
| Add a new exercise animation | `generate_exercises.py` | Per-row animation definitions |
| Regenerate the spritesheet | Run `python generate_exercises.py` | Outputs to `assets/developer/exercise_spritesheet.png` |

## Finding Things

| To understand... | Grep for / Look at |
|------------------|-------------------|
| How animation rows map to exercises | `exercises.json` in project root — `animationRow` field |
| Where the output PNG lands | `assets/developer/exercise_spritesheet.png` |
| Character frame dimensions | `generate.py` — 32x32 per frame |

## Gotchas

- Running `generate.py` alone generates the base character; `generate_exercises.py` is the one that produces the full spritesheet used at runtime
- The `assets/` subfolder here mirrors the project root `assets/developer/` — the output path is what the Go runtime loads
- After regenerating, rebuild the Go binary to pick up the new PNG (it's embedded or loaded at startup)
