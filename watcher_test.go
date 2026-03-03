package main

import (
	"strings"
	"testing"
)

// ============================================================
// parseLine basics
// ============================================================

func TestParseLine_InvalidJSON(t *testing.T) {
	w := newParseState()
	events := w.parseLine("not json")
	if len(events) != 0 {
		t.Errorf("expected no events for invalid JSON, got %d", len(events))
	}
}

func TestParseLine_UserPrompt(t *testing.T) {
	w := newParseState()
	line := makeUserPrompt("implement the feature")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventQuest {
		t.Errorf("expected EventQuest, got %v", evt.Type)
	}
	if evt.Details == "" {
		t.Error("expected non-empty Details")
	}
	if !strings.Contains(evt.Details, "implement the feature") {
		t.Errorf("expected Details to contain prompt text, got %q", evt.Details)
	}
}

func TestParseLine_UserPrompt_Truncated(t *testing.T) {
	w := newParseState()
	longText := strings.Repeat("a", 200)
	line := makeUserPrompt(longText)
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventQuest {
		t.Errorf("expected EventQuest, got %v", evt.Type)
	}
	// Details should be truncated (max 100 chars + "...")
	if len(evt.Details) > 103 {
		t.Errorf("expected truncated details, got length %d: %q", len(evt.Details), evt.Details)
	}
	if !strings.HasSuffix(evt.Details, "...") {
		t.Errorf("expected truncated details to end with '...', got %q", evt.Details)
	}
}

func TestParseLine_AssistantThinking_Short(t *testing.T) {
	w := newParseState()
	line := makeAssistantThinking("I should check the imports first")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventThinking {
		t.Errorf("expected EventThinking, got %v", evt.Type)
	}
	if evt.Details != "Thinking..." {
		t.Errorf("expected 'Thinking...', got %q", evt.Details)
	}
	if evt.ThoughtText != "I should check the imports first" {
		t.Errorf("expected ThoughtText to be set, got %q", evt.ThoughtText)
	}
}

func TestParseLine_AssistantThinking_Long(t *testing.T) {
	w := newParseState()
	// Thinking longer than 500 chars → "Deep thinking..."
	longThinking := strings.Repeat("a", 600)
	line := makeAssistantThinking(longThinking)
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventThinking {
		t.Errorf("expected EventThinking, got %v", evt.Type)
	}
	if evt.Details != "Deep thinking..." {
		t.Errorf("expected 'Deep thinking...', got %q", evt.Details)
	}
}

func TestParseLine_AssistantText(t *testing.T) {
	w := newParseState()
	line := makeAssistantText("Here is the result you requested.")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventThinking {
		t.Errorf("expected EventThinking, got %v", evt.Type)
	}
	if evt.Details == "" {
		t.Error("expected non-empty Details")
	}
	// Text is truncated at 40 chars
	if len(evt.Details) > 43 {
		t.Errorf("expected details truncated at 40+ellipsis, got length %d", len(evt.Details))
	}
}

// ============================================================
// Tool use events
// ============================================================

func TestParseLine_ToolUse_Read(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Read", "tu_001", map[string]any{"file_path": "/tmp/foo.go"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventReading {
		t.Errorf("expected EventReading, got %v", evt.Type)
	}
	if evt.ToolName != "Read" {
		t.Errorf("expected ToolName 'Read', got %q", evt.ToolName)
	}
}

func TestParseLine_ToolUse_Glob(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Glob", "tu_002", map[string]any{"pattern": "**/*.go"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventReading {
		t.Errorf("expected EventReading for Glob, got %v", evt.Type)
	}
}

func TestParseLine_ToolUse_Grep(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Grep", "tu_003", map[string]any{"pattern": "func main"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventReading {
		t.Errorf("expected EventReading for Grep, got %v", evt.Type)
	}
}

func TestParseLine_ToolUse_Bash(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Bash", "tu_004", map[string]any{"command": "ls -la"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventBash {
		t.Errorf("expected EventBash, got %v", evt.Type)
	}
	if evt.ToolName != "Bash" {
		t.Errorf("expected ToolName 'Bash', got %q", evt.ToolName)
	}
}

func TestParseLine_ToolUse_GitPush(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Bash", "tu_005", map[string]any{"command": "git push origin main"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventGitPush {
		t.Errorf("expected EventGitPush, got %v", evt.Type)
	}
	if evt.Details != "SHIPPED!" {
		t.Errorf("expected Details 'SHIPPED!', got %q", evt.Details)
	}
}

func TestParseLine_ToolUse_Write(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Write", "tu_006", map[string]any{"file_path": "/tmp/out.go", "content": "package main"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventWriting {
		t.Errorf("expected EventWriting, got %v", evt.Type)
	}
	if evt.ToolName != "Write" {
		t.Errorf("expected ToolName 'Write', got %q", evt.ToolName)
	}
}

func TestParseLine_ToolUse_Edit(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Edit", "tu_007", map[string]any{"file_path": "/tmp/out.go", "old_string": "x", "new_string": "y"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventWriting {
		t.Errorf("expected EventWriting for Edit, got %v", evt.Type)
	}
}

func TestParseLine_ToolUse_Task(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("Task", "tu_task_1", map[string]any{
		"description":   "Search for patterns",
		"subagent_type": "claude-haiku-4-5",
		"prompt":        "Find all usages of foo",
	})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventSpawnAgent {
		t.Errorf("expected EventSpawnAgent, got %v", evt.Type)
	}
	if !strings.Contains(evt.Details, "claude-haiku-4-5") {
		t.Errorf("expected Details to contain subagent_type, got %q", evt.Details)
	}
	if evt.ToolUseID != "tu_task_1" {
		t.Errorf("expected ToolUseID 'tu_task_1', got %q", evt.ToolUseID)
	}
	// Agent should be tracked
	if _, ok := w.ActiveTaskAgents["tu_task_1"]; !ok {
		t.Error("expected tu_task_1 to be tracked in ActiveTaskAgents")
	}
}

func TestParseLine_ToolUse_EnterPlanMode(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("EnterPlanMode", "tu_plan_1", map[string]any{})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventPlanStart {
		t.Errorf("expected EventPlanStart, got %v", evt.Type)
	}
	if evt.ToolName != "EnterPlanMode" {
		t.Errorf("expected ToolName 'EnterPlanMode', got %q", evt.ToolName)
	}
}

func TestParseLine_ToolUse_ExitPlanMode(t *testing.T) {
	// ExitPlanMode emits EventAskUser (not EventPlanApproved — approval comes via tool_result)
	w := newParseState()
	line := makeAssistantToolUse("ExitPlanMode", "tu_exit_1", map[string]any{"plan": "do the thing"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventAskUser {
		t.Errorf("expected EventAskUser, got %v", evt.Type)
	}
	// PendingPlanApproval should be set to the tool use ID
	if w.PendingPlanApproval != "tu_exit_1" {
		t.Errorf("expected PendingPlanApproval to be 'tu_exit_1', got %q", w.PendingPlanApproval)
	}
}

func TestParseLine_ToolUse_AskUserQuestion(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("AskUserQuestion", "tu_ask_1", map[string]any{"question": "Which approach?"})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventAskUser {
		t.Errorf("expected EventAskUser, got %v", evt.Type)
	}
	if evt.ToolName != "AskUserQuestion" {
		t.Errorf("expected ToolName 'AskUserQuestion', got %q", evt.ToolName)
	}
}

func TestParseLine_ToolUse_TodoWrite(t *testing.T) {
	w := newParseState()
	line := makeAssistantToolUse("TodoWrite", "tu_todo_1", map[string]any{
		"todos": []map[string]any{
			{"content": "Write tests", "status": "in_progress"},
			{"content": "Deploy", "status": "pending"},
			{"content": "Review PR", "status": "completed"},
		},
	})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventTodoUpdate {
		t.Errorf("expected EventTodoUpdate, got %v", evt.Type)
	}
	if len(evt.TodoItems) != 3 {
		t.Errorf("expected 3 TodoItems, got %d", len(evt.TodoItems))
	}
	// CurrentTodos should be updated on the watcher
	if len(w.CurrentTodos) != 3 {
		t.Errorf("expected watcher.CurrentTodos to have 3 items, got %d", len(w.CurrentTodos))
	}
	// Details should reflect counts
	if !strings.Contains(evt.Details, "1/3") {
		t.Errorf("expected '1/3 done' in Details, got %q", evt.Details)
	}
}

// ============================================================
// System messages
// ============================================================

func TestParseLine_SystemCompact(t *testing.T) {
	w := newParseState()
	line := makeSystemCompact(50000)
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventCompact {
		t.Errorf("expected EventCompact, got %v", evt.Type)
	}
	if evt.CompactInfo == nil {
		t.Error("expected CompactInfo to be set")
	} else if evt.CompactInfo.PreTokens != 50000 {
		t.Errorf("expected PreTokens 50000, got %d", evt.CompactInfo.PreTokens)
	}
	// Details should mention the token count
	if !strings.Contains(evt.Details, "50k") {
		t.Errorf("expected Details to mention '50k', got %q", evt.Details)
	}
}

func TestParseLine_SystemCompact_NoMetadata(t *testing.T) {
	w := newParseState()
	line := makeSystemMessage("compact_boundary")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventCompact {
		t.Errorf("expected EventCompact, got %v", evt.Type)
	}
	if evt.Details != "Conversation compacted" {
		t.Errorf("expected 'Conversation compacted', got %q", evt.Details)
	}
}

func TestParseLine_SystemTurnComplete(t *testing.T) {
	w := newParseState()
	line := makeSystemMessage("stop_hook_summary")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventTurnComplete {
		t.Errorf("expected EventTurnComplete, got %v", evt.Type)
	}
}

func TestParseLine_SystemTurnDuration(t *testing.T) {
	// Newer Claude Code versions emit "turn_duration" instead of "stop_hook_summary"
	w := newParseState()
	line := makeSystemMessage("turn_duration")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventTurnComplete {
		t.Errorf("expected EventTurnComplete for turn_duration, got %v", evt.Type)
	}
}

func TestParseLine_ToolUse_Agent(t *testing.T) {
	// Newer Claude Code uses "Agent" tool name instead of "Task"
	w := newParseState()
	line := makeAssistantToolUse("Agent", "tu_agent_new", map[string]any{
		"description":   "Explore codebase",
		"subagent_type": "Explore",
		"prompt":        "Find all API endpoints",
	})
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventSpawnAgent {
		t.Errorf("expected EventSpawnAgent for Agent tool, got %v", evt.Type)
	}
	if !strings.Contains(evt.Details, "Explore") {
		t.Errorf("expected Details to contain subagent_type 'Explore', got %q", evt.Details)
	}
	if _, ok := w.ActiveTaskAgents["tu_agent_new"]; !ok {
		t.Error("expected Agent tool to be tracked in ActiveTaskAgents")
	}
}

func TestParseLine_SystemInit_Default(t *testing.T) {
	w := newParseState()
	// Unknown system subtypes fall through to the default EventSystemInit
	line := makeSystemMessage("session_start")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventSystemInit {
		t.Errorf("expected EventSystemInit, got %v", evt.Type)
	}
}

func TestParseLine_SystemLocalCommand_NoEvent(t *testing.T) {
	w := newParseState()
	line := makeSystemMessage("local_command")
	events := w.parseLine(line)
	if len(events) != 0 {
		t.Errorf("expected no events for local_command, got %d", len(events))
	}
}

// ============================================================
// Result messages
// ============================================================

func TestParseLine_ResultSuccess(t *testing.T) {
	w := newParseState()
	line := makeResultMessage("success")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventSuccess {
		t.Errorf("expected EventSuccess, got %v", evt.Type)
	}
}

func TestParseLine_ResultError(t *testing.T) {
	w := newParseState()
	line := makeResultMessage("error_max_turns")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventError {
		t.Errorf("expected EventError, got %v", evt.Type)
	}
	if !evt.IsError {
		t.Error("expected IsError to be true")
	}
}

func TestParseLine_ResultErrorDuringExecution(t *testing.T) {
	w := newParseState()
	line := makeResultMessage("error_during_execution")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventError {
		t.Errorf("expected EventError, got %v", evt.Type)
	}
}

// ============================================================
// State tracking
// ============================================================

func TestParseLine_TokenUsageTracked(t *testing.T) {
	w := newParseState()
	line := makeAssistantTextWithUsage("hello", 1200, 300)
	_ = w.parseLine(line)

	if w.LastTokenUsage == nil {
		t.Fatal("expected LastTokenUsage to be set")
	}
	if w.LastTokenUsage.InputTokens != 1200 {
		t.Errorf("expected InputTokens 1200, got %d", w.LastTokenUsage.InputTokens)
	}
	if w.LastTokenUsage.OutputTokens != 300 {
		t.Errorf("expected OutputTokens 300, got %d", w.LastTokenUsage.OutputTokens)
	}
}

func TestParseLine_TokenUsage_AttachedToEvent(t *testing.T) {
	w := newParseState()
	// First set usage via a text message
	_ = w.parseLine(makeAssistantTextWithUsage("setup", 500, 100))
	// Then tool use should carry the LastTokenUsage
	events := w.parseLine(makeAssistantToolUse("Read", "tu_r1", map[string]any{"file_path": "/tmp/x"}))
	if len(events) == 0 {
		t.Fatal("expected events from tool use")
	}
	if events[0].TokenUsage == nil {
		t.Error("expected TokenUsage to be attached to tool use event")
	}
}

func TestParseLine_TaskAgentTracking(t *testing.T) {
	w := newParseState()

	// 1. Spawn an agent
	spawnLine := makeAssistantToolUse("Task", "tu_agent_42", map[string]any{
		"description":   "do work",
		"subagent_type": "haiku",
		"prompt":        "find things",
	})
	events := w.parseLine(spawnLine)
	if len(events) == 0 || events[0].Type != EventSpawnAgent {
		t.Fatalf("expected EventSpawnAgent, got %v", events)
	}
	if _, ok := w.ActiveTaskAgents["tu_agent_42"]; !ok {
		t.Fatal("expected agent to be tracked in ActiveTaskAgents")
	}

	// 2. Complete the agent via tool_result
	resultLine := makeToolResult("tu_agent_42", false)
	events = w.parseLine(resultLine)

	// Should emit EventAgentComplete
	foundComplete := false
	for _, e := range events {
		if e.Type == EventAgentComplete {
			foundComplete = true
			if e.Details != "haiku" {
				t.Errorf("expected EventAgentComplete.Details 'haiku', got %q", e.Details)
			}
		}
	}
	if !foundComplete {
		t.Error("expected EventAgentComplete event after tool_result")
	}

	// Agent should be removed from tracking
	if _, ok := w.ActiveTaskAgents["tu_agent_42"]; ok {
		t.Error("expected agent to be removed from ActiveTaskAgents after completion")
	}
}

func TestParseLine_PermissionEscalation(t *testing.T) {
	w := newParseState()

	// The escalation condition is: isElevated && !wasElevated
	// wasElevated is true when prevMode == "" OR prevMode is already elevated.
	// So escalation only fires when transitioning from the literal "default" string
	// to an elevated mode.

	// 1. Set up "default" mode via a user prompt
	_ = w.parseLine(makeUserPromptWithMode("please do something", "default"))
	if w.LastPermissionMode != "default" {
		t.Fatalf("expected LastPermissionMode 'default', got %q", w.LastPermissionMode)
	}
	if w.EscalationArmed {
		t.Error("EscalationArmed should not be set after default permission mode")
	}

	// 2. Transition to acceptEdits — EscalationArmed should now be set
	_ = w.parseLine(makeUserPromptWithMode("now do it with permissions", "acceptEdits"))
	if !w.EscalationArmed {
		t.Error("expected EscalationArmed to be true after transition from default to acceptEdits")
	}

	// 3. Next tool_use should fire EventPermissionEscalation
	events := w.parseLine(makeAssistantToolUse("Bash", "tu_perm_1", map[string]any{"command": "ls"}))

	foundEscalation := false
	for _, e := range events {
		if e.Type == EventPermissionEscalation {
			foundEscalation = true
			if e.Details != "acceptEdits" {
				t.Errorf("expected Details 'acceptEdits', got %q", e.Details)
			}
		}
	}
	if !foundEscalation {
		t.Error("expected EventPermissionEscalation after tool_use in elevated mode")
	}

	// EscalationArmed should be cleared after firing
	if w.EscalationArmed {
		t.Error("EscalationArmed should be cleared after firing escalation event")
	}
}

func TestParseLine_PermissionEscalation_FromDefault_BypassPermissions(t *testing.T) {
	w := newParseState()

	// Transition from literal "default" to bypassPermissions should arm escalation
	_ = w.parseLine(makeUserPromptWithMode("setup", "default"))
	_ = w.parseLine(makeUserPromptWithMode("go for it", "bypassPermissions"))
	if !w.EscalationArmed {
		t.Error("expected EscalationArmed after transition from default to bypassPermissions")
	}
}

func TestParseLine_PermissionEscalation_NotArmed_FromEmpty(t *testing.T) {
	// When prevMode is "" (never set), wasElevated is true, so escalation does NOT arm.
	// This captures the specific behavior: going from no-mode to acceptEdits doesn't arm.
	w := newParseState()

	_ = w.parseLine(makeUserPromptWithMode("go for it", "acceptEdits"))
	if w.EscalationArmed {
		t.Error("EscalationArmed should NOT be set when transitioning from empty mode to acceptEdits (wasElevated treats empty as elevated)")
	}
}

func TestParseLine_PlanApproval(t *testing.T) {
	w := newParseState()

	// 1. ExitPlanMode → sets PendingPlanApproval
	_ = w.parseLine(makeAssistantToolUse("ExitPlanMode", "tu_plan_exit", map[string]any{}))
	if w.PendingPlanApproval != "tu_plan_exit" {
		t.Fatalf("expected PendingPlanApproval 'tu_plan_exit', got %q", w.PendingPlanApproval)
	}

	// 2. Successful tool_result with the same ID → EventPlanApproved
	events := w.parseLine(makeToolResult("tu_plan_exit", false))

	foundApproved := false
	for _, e := range events {
		if e.Type == EventPlanApproved {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Error("expected EventPlanApproved after successful tool_result for ExitPlanMode")
	}

	// PendingPlanApproval should be cleared
	if w.PendingPlanApproval != "" {
		t.Errorf("expected PendingPlanApproval to be cleared, got %q", w.PendingPlanApproval)
	}
}

func TestParseLine_PlanApproval_ErrorDoesNotApprove(t *testing.T) {
	w := newParseState()

	// ExitPlanMode
	_ = w.parseLine(makeAssistantToolUse("ExitPlanMode", "tu_plan_rejected", map[string]any{}))

	// Error tool_result should NOT fire EventPlanApproved
	events := w.parseLine(makeToolResult("tu_plan_rejected", true))

	for _, e := range events {
		if e.Type == EventPlanApproved {
			t.Error("should not emit EventPlanApproved when tool_result is an error")
		}
	}
}

// ============================================================
// Think level detection
// ============================================================

func TestDetectThinkLevel(t *testing.T) {
	tests := []struct {
		input    string
		expected ThinkLevel
	}{
		{"ultrathink about this", ThinkUltra},
		{"ULTRATHINK", ThinkUltra},
		{"think harder about the problem", ThinkHarder},
		{"please think hard", ThinkHard},
		{"think deeply about it", ThinkHard},
		{"think carefully", ThinkHard},
		{"deep think on this", ThinkHard},
		{"really think about it", ThinkNormal},
		{"just do it", ThinkNone},
		{"implement the feature", ThinkNone},
		{"", ThinkNone},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := detectThinkLevel(tc.input)
			if got != tc.expected {
				t.Errorf("detectThinkLevel(%q) = %v, want %v", tc.input, got, tc.expected)
			}
		})
	}
}

func TestParseLine_UserPrompt_ThinkHard(t *testing.T) {
	w := newParseState()
	line := makeUserPrompt("think hard about the architecture")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventThinkHard {
		t.Errorf("expected EventThinkHard, got %v", evt.Type)
	}
	if evt.ThinkLevel != ThinkHard {
		t.Errorf("expected ThinkLevel ThinkHard, got %v", evt.ThinkLevel)
	}
}

func TestParseLine_UserPrompt_Ultrathink(t *testing.T) {
	w := newParseState()
	line := makeUserPrompt("ultrathink this entire system")
	evt := mustParseOneLine(t, w, line)

	if evt.Type != EventThinkHard {
		t.Errorf("expected EventThinkHard, got %v", evt.Type)
	}
	if evt.ThinkLevel != ThinkUltra {
		t.Errorf("expected ThinkLevel ThinkUltra, got %v", evt.ThinkLevel)
	}
}

// ============================================================
// Truncation
// ============================================================

func TestTruncate(t *testing.T) {
	tests := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hello..."},
		{"exactly ten", 11, "exactly ten"},
		{"hello\nworld", 20, "hello world"},
		{"  spaces  ", 20, "spaces"},
		{"", 10, ""},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := truncate(tc.input, tc.maxLen)
			if got != tc.expected {
				t.Errorf("truncate(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.expected)
			}
		})
	}
}

func TestTruncate_NewlinesReplacedWithSpaces(t *testing.T) {
	got := truncate("line1\nline2\nline3", 50)
	if strings.Contains(got, "\n") {
		t.Errorf("expected no newlines in truncated result, got %q", got)
	}
	if !strings.Contains(got, "line1 line2") {
		t.Errorf("expected spaces instead of newlines, got %q", got)
	}
}
