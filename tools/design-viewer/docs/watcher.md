---
component: Watcher
source: watcher.go
type: orchestrator
---

# Watcher

Owns file watching and event parsing. Monitors Claude Code JSONL files, parses lines into typed events, emits them through a channel for the game loop to consume.

## FindProjectConversation

Converts project path to Claude's encoded format (`/Users/foo/project` â†' `-Users-foo-project`), constructs `~/.claude/projects/[encoded]/`, finds newest `.jsonl` file (excluding agent- prefixed subagent sessions). Returns error if directory or files don't exist.

## StartLive

Opens file, seeks to end, begins [tailFile](#tailfile) goroutine. Emits `EventSystemInit` on success.

## tailFile

Polls file every 100ms. When size grows, seeks to last position, scans new lines, sends [parseLine](#parseline) results through Events channel. Every 2 seconds checks for newer conversation files via [checkForNewerFile](#checkfornewerfile) â€" Claude Code creates new files after compaction or plan approval.

## checkForNewerFile

Calls [findNewestConversation](#findnewestconversation), compares mod time. If different and newer, switches filePath, resets read position, emits switch notification. Defers plan approval trigger until first user message in new conversation.

## parseLine

Unmarshals JSON line, dispatches by type: system, assistant, user, result, summary. Each parser extracts relevant data and returns zero or more Events.

### parseSystemMessage

Handles `compact_boundary` (emits EventCompact with token count), `stop_hook_summary` (emits EventTurnComplete), session start.

### parseAssistantMessage

Updates LastTokenUsage from message.usage. Parses content array for tool_use (dispatches to [parseToolUse](#parsetooluse)), thinking blocks, text. Fires permission escalation event on first tool_use after elevated mode transition.

### parseUserMessage

Detects permission mode changes. Processes tool_result items (checks for Task completion, plan approval). Arms escalation flag on mode transition to acceptEdits/bypassPermissions. Emits EventQuest for user prompts, EventThinkHard for think-level detection.

### parseToolUse

Routes by tool name: glob/read/grep/websearch â†' EventReading, bash â†' EventBash (detects git push â†' EventGitPush), edit/write â†' EventWriting, task â†' EventSpawnAgent (tracks tool_use_id for completion), todowrite â†' EventTodoUpdate, enterplanmode â†' EventPlanStart, exitplanmode â†' EventAskUser (pending approval).

## State tracking

LastTokenUsage feeds mana bar. CurrentTodos from todowrite. ActiveTaskAgents maps tool_use_id to agent type for poof-on-completion detection. PendingPlanApproval tracks exitplanmode awaiting user acceptance. LastPermissionMode + EscalationArmed coordinate escalation event firing.
