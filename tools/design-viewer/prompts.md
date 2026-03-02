# Design Viewer — Doc Writing Guide

Prompts and principles for generating design docs that go into the viewer.

---

## The voice

You're writing architecture notes — the kind a senior dev scribbles on a whiteboard to explain how the system hangs together. Not a reference manual. Not a spec. Just: what talks to what, what owns what, and what happens when things fire.

Write like this:

> Orders come from the API handler → validation service → repository.
> The handler owns the HTTP response lifecycle. The repository owns
> persistence. Neither knows about the other's internals.

Not like this:

> | Input | Type | Source |
> |-------|------|--------|
> | `orders` | `Vec<Order>` | `OrderRepository::fetch_all()` → `OrderService::validate()` → `ApiHandler::list_orders()` |

The first one you read and understand in 3 seconds.
The second one you parse. Tables are for lookup.
These docs are for understanding.

**No tables. No type annotations. No code fences. No signature dumps.**
Cross-links do the precision work — `[OrderService](order-service.md#validate)`
is the drill-down. The prose stays at design altitude.

---

## What to cover

For each component, service, module, or handler — three things:

1. **What it does** (one line)
2. **Where its data comes from** (trace to origin in prose, with links)
3. **What it owns and why** (state, resources, invariants, what must not change)

For modules with interesting event flows (messages, callbacks,
async chains, pub/sub), add a section per flow. Write the chain
as a sentence:

> Request arrives → auth middleware validates token → handler
> deserializes body → service applies business rules → repository
> persists → event emitted on the bus. Handler owns the error
> response. Service owns the validation. Repository owns the
> transaction boundary.

Skip flows that are obvious (getter returns a field, config
read from env). Only document flows where the reader would ask
"wait, how does that actually get there?"

---

## What to skip

- **Rendering / display details** — unless they reveal a data contract
- **Prop/parameter inventories** — the reader can check the source for signatures
- **Implementation mechanics** — no variable names, no loop structures, no error handling boilerplate
- **Numbered step lists** — if a chain needs 8 numbered steps, it's too detailed. Compress to a sentence with links.

---

## Front matter

Every doc file starts with YAML front matter. The viewer uses it for the component tag and the info tooltip.

```
---
component: ComponentName
source: path/to/source/file
type: orchestrator | service | handler | store | hook | component | runtime
---
```

Any extra key-value pairs show up in the tooltip. Add whatever's useful (e.g. `depends-on: redis`, `protocol: gRPC`).

---

## Cross-linking

Standard markdown links. The viewer resolves across all loaded files.

### Link forms

- Same file: `[label](#section-name)`
- Other file: `[label](other-file.md#section-name)`
- Top of file: `[label](other-file.md)`
- From subdirectory: `[label](../other-file.md#section)` — relative paths work

### How anchors resolve

Anchors map to H1/H2/H3 headings. The viewer slugifies the heading text:
`Start Session` → `start-session`, `start_session` → `start-session`.

- **Case doesn't matter** — `#Start-Session` and `#start-session` both work
- **Underscores = hyphens** — `#start_session` matches `## start-session`
- **Fuzzy fallback** — all non-alphanumeric stripped, so `#startsession` also resolves
- **`.md` extension is optional** — `other-file#section` and `other-file.md#section` both work

### What generates valid anchors

Every heading (H1, H2, H3, etc.) in every loaded file becomes a linkable section. The anchor is the heading text, slugified. Nothing else creates anchors — no `<a name>`, no custom IDs.

If a file has content before its first heading, that becomes an `(intro)` section — but don't link to it directly, link to the file instead: `[label](file.md)`.

### Unresolved links

Links that don't match any heading show up as amber (not broken — just not yet written). When clicked, they land in the unresolved panel. This is by design — write docs incrementally and let amber links show you what's missing.

### Common mistakes

- `[label](docs/file.md#section)` — don't include the `docs/` prefix. Links are relative to the doc's own directory.
- `[label](#My Section Name)` — don't use spaces. Use the slugified form: `#my-section-name`
- `[label](file.md#function_name())` — don't include parens. Strip them: `#function_name`

### Link aggressively

Every time you mention another component by name, make it a link. The reader drills down by clicking — that's the whole point of the viewer. A doc with no links is a dead end.

---

## Generating with an LLM

### Initial prompt

```
You're writing architecture notes — the kind a senior dev scribbles
on a whiteboard to explain how the system hangs together. Not a
reference manual. Not a spec.

Read the source files listed below and generate design docs.
One .md file per component/module. For each one:

1. What it does (one line)
2. Where its data comes from (trace to origin in prose, with
   cross-reference links)
3. What it owns and why (state, invariants, resources)

For interesting event/data flows, write the chain as a sentence:

  Request → middleware → handler → service → repository → event bus.
  Handler owns the response. Service owns validation.

Not as numbered step lists or tables.

Write like this:
  Orders come from the API handler → validation service →
  repository. The handler owns the response lifecycle.

Not like this:
  | Prop | Type | Source |
  |------|------|--------|
  | orders | Vec<Order> | OrderRepository → OrderService → Handler |

No tables. No type annotations. No code fences.
No prop/parameter inventories. No rendering details.
Cross-link every component mention: [Name](file.md#section).

Source files:
[paste or list files here]
```

### Iterative exploration

1. Start with one entry-point doc (a walkthrough or the top-level orchestrator)
2. Load in viewer, click around
3. Amber links = sections not yet written
4. Click the ones you care about — they land in the unresolved panel
5. Hit "copy generate prompt" → paste to LLM
6. LLM returns the missing sections — add to the right `.md` file
7. Reload, keep exploring

You only generate what you actually need to understand.

### Course-correcting the output

If the LLM produces tables, type listings, or numbered step chains:

> That's too detailed. Rewrite as prose — one sentence for the
> chain, cross-links for precision. No tables, no types, no
> code blocks. Design altitude, not reference manual.

If it describes rendering/display instead of data flow:

> Skip how it looks. Document where the data comes from and
> what state it owns. The reader wants to trace a value from
> origin to destination, not understand the layout.
