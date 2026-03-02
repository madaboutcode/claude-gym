# tools/design-viewer — Architecture Doc Viewer

**Updated:** 2026-03-02

## What This Module Does

A standalone HTML/JS tool for browsing architecture design documents. It's completely independent from the Go runtime — no build step, just open `index.html` in a browser. Design docs are written in a specific prose-first style (see `prompts.md`) and rendered with cross-linking support.

## Entry Points

| Task | File | What to look for |
|------|------|-----------------|
| Open the viewer | `index.html` | Open in browser — no server needed |
| Understand doc style/voice | `prompts.md` | Writing principles for architecture docs |
| Change viewer appearance | `viewer.css` | Styling |
| Add viewer behavior | `viewer.js` | Doc loading, cross-link rendering |
| See planned improvements | `NEXT-ITERATION.spec.md` | Feature spec for next version |

## Finding Things

| To understand... | Grep for / Look at |
|------------------|-------------------|
| How docs are linked to each other | `viewer.js` — cross-link pattern |
| Doc writing conventions | `prompts.md` — prose-first, no tables |

## Gotchas

- Docs are prose, not tables — see `prompts.md` before writing new ones. The voice is "whiteboard explanation," not "reference manual"
- This tool is for the project's own design docs, not for end users of claude-gym
