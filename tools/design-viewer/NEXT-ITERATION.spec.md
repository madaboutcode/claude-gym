# Design Viewer: Next Iteration Spec

## What exists now

`tools/design-viewer/` — a working minimal viewer. Markdown files with YAML front matter, H2 sections per function, standard markdown links for cross-references, inline expand/zoom/unresolved-tracking in the viewer. Good enough for exploration but limited by markdown's conventions.

---

## The problem with the current approach

Markdown links have no built-in namespacing. `[foo](#bar)` is ambiguous if two components both have a `#bar` section. The current workaround is one-file-per-component plus `file.md#section` syntax — workable but awkward to author and the LLM can make mistakes because it's just generating markdown, not a distinct intentional format.

Also the content itself is full prose — there's no structural way to say "this line is a step, this line is a cross-reference to another component."

---

## The proper format

A **custom text format** — distinct enough that an LLM generating it can't accidentally fall back on markdown or code conventions. Looks like pseudocode but is explicitly at intent level.

### File-level declarations

```
@package ai_runtime;

@include domain_agents    // pulls in domain_agents.pseudo as if inlined here
@include session_runner
```

`@package` declares the namespace for this file's components. `@include` merges another file — all its components are available for cross-reference without path gymnastics.

### Component declaration

```
class ExecutionManager {
    ...
}

trait AgentSink {
    ...
}

interface CompletionPolicy {
    ...
}
```

`class`, `trait`, `interface` — loose, pick whatever fits the concept. No strict rules.

### Function bodies

```
class ExecutionManager {

    start_session(session_id) {
        check no existing session is running #ai_runtime::ExecutionRegistry.guard(session_id)
        mark the session as in_progress in the manifest
        build all the services we need #ai_runtime::ExecutionManager.build_services()
        kick the runner loop off in the background #runner::SessionRunner.run()
        tell SSE clients execution has started
    }

    build_services() {
        spin up two agent factories — one for impl agents, one for architect
        wire up the dispatch coordinator #domain_agents::DispatchCoordinator.new()
        wire up the architect coordinator #domain_agents::ArchitectTurnCoordinator.new()
        return the assembled service graph
    }

}
```

Body is **prose at intent level** — no variable declarations, no type annotations, no boilerplate. Just what each step is doing and why. A plain text line is a step. A `#package::Component.function()` inline in a line is a drillable cross-reference.

### The reference syntax

```
#package::Component.function(args...)
```

- `#` sigil marks it as a reference — distinct, parseable, unambiguous
- `package::Component` fully qualifies it — no ambiguity across files
- `.function(args...)` identifies the target section — args are just hints, not parsed
- Can appear anywhere in a prose line, mid-sentence

The viewer parses these out and makes them clickable. Click → expands inline at that point. Click again → collapses. Zoom → that function becomes your root.

---

## Viewer behaviour (same as current, refined)

- **Expand inline** — clicking a `#reference` expands the target function nested right there, with component tag showing origin
- **Zoom** — ↗ on any function header zooms it to root, breadcrumb navigation back
- **Unresolved** — references that don't resolve show amber; clicking them adds to unresolved panel
- **Generate prompt** — unresolved panel has "copy prompt" that gives the LLM exactly what it needs to generate the missing section
- **Lazy generation** — you don't write everything upfront; amber links are your frontier, you expand the map as you explore

---

## What the LLM generation prompt looks like

```
Read these source files and generate a .pseudo file.

Format:
  @package <name>;

  class ComponentName {

    function_name(args) {
      prose at intent level — what each step does and why, not syntax
      drillable cross-references inline: #package::Component.function()
      skip: variable declarations, type annotations, boilerplate, error handling noise
    }

  }

Source files:
[paste here]
```

Haiku is sufficient for generation. Cheap, fast, and the format is simple enough that it won't hallucinate structure.

---

## Why a custom format

The existing markdown approach works but an LLM generating it can get confused — it's just generating markdown, so it might use markdown conventions for things that don't map cleanly (nesting, code blocks, etc.). The `.pseudo` format is distinct — there's nothing else that looks like it, so the LLM has a clean target and won't drift into familiar patterns.

---

## File naming convention

```
tools/design-viewer/pseudo/
  execution-manager.pseudo     (@package ai_runtime)
  session-runner.pseudo        (@package runner)
  domain-agents.pseudo         (@package domain_agents)
  walkthrough.pseudo           (@package walkthrough — entry point story)
```

The viewer loads a `manifest.txt` listing which `.pseudo` files to parse, same as the current markdown manifest.

---

## Open questions for when we pick this up

1. Does the viewer need a build step or stay zero-dependency HTML/JS?
2. Should `@include` be resolved at load time (merge all into one namespace) or lazily (fetch on first reference)?
3. Can the same viewer serve both `.md` and `.pseudo` files, or do they need separate viewers?
4. For the lazy LLM generation: does the viewer call an API directly, or copy a prompt to clipboard (current approach)?

---

## Status

Not started. Current viewer (`tools/design-viewer/`) is the working minimal version — use that in the meantime.
