package main

import (
	"encoding/json"
	"os"
	"testing"
)

// createTempJSONL creates a temp file with the given JSONL lines and returns the path.
// The file is cleaned up when the test finishes.
func createTempJSONL(t *testing.T, lines ...string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "test-*.jsonl")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	for _, line := range lines {
		f.WriteString(line + "\n")
	}
	f.Close()
	return f.Name()
}

// appendToFile appends a line to an existing file
func appendToFile(t *testing.T, path, line string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("failed to open file for append: %v", err)
	}
	defer f.Close()
	f.WriteString(line + "\n")
}

// makeUserPrompt returns a JSONL line for a user prompt message with text content.
func makeUserPrompt(text string) string {
	return makeUserPromptWithMode(text, "")
}

// makeUserPromptWithMode returns a JSONL line for a user prompt with an explicit permissionMode.
func makeUserPromptWithMode(text, permissionMode string) string {
	content, _ := json.Marshal(text)
	msg := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": json.RawMessage(content),
		},
	}
	if permissionMode != "" {
		msg["permissionMode"] = permissionMode
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeAssistantToolUse returns a JSONL line for an assistant message containing a tool_use block.
func makeAssistantToolUse(toolName, toolID string, input map[string]any) string {
	inputBytes, _ := json.Marshal(input)
	content := []map[string]any{
		{
			"type":  "tool_use",
			"id":    toolID,
			"name":  toolName,
			"input": json.RawMessage(inputBytes),
		},
	}
	contentBytes, _ := json.Marshal(content)
	msg := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":    "assistant",
			"content": json.RawMessage(contentBytes),
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeToolResult returns a JSONL line for a user message containing a tool_result block.
func makeToolResult(toolUseID string, isError bool) string {
	item := map[string]any{
		"type":        "tool_result",
		"tool_use_id": toolUseID,
		"is_error":    isError,
	}
	if isError {
		item["content"] = json.RawMessage(`"something went wrong"`)
	} else {
		item["content"] = json.RawMessage(`"ok"`)
	}
	content := []map[string]any{item}
	contentBytes, _ := json.Marshal(content)
	msg := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": json.RawMessage(contentBytes),
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeSystemMessage returns a JSONL line for a system message with the given subtype.
func makeSystemMessage(subtype string) string {
	msg := map[string]any{
		"type":    "system",
		"subtype": subtype,
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeSystemCompact returns a JSONL line for a compact_boundary system message with metadata.
func makeSystemCompact(preTokens int) string {
	msg := map[string]any{
		"type":    "system",
		"subtype": "compact_boundary",
		"compactMetadata": map[string]any{
			"trigger":   "manual",
			"preTokens": preTokens,
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeAssistantText returns a JSONL line for an assistant message with a text block.
func makeAssistantText(text string) string {
	content := []map[string]any{
		{
			"type": "text",
			"text": text,
		},
	}
	contentBytes, _ := json.Marshal(content)
	msg := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":    "assistant",
			"content": json.RawMessage(contentBytes),
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeAssistantThinking returns a JSONL line for an assistant message with a thinking block.
func makeAssistantThinking(thinking string) string {
	content := []map[string]any{
		{
			"type":     "thinking",
			"thinking": thinking,
		},
	}
	contentBytes, _ := json.Marshal(content)
	msg := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":    "assistant",
			"content": json.RawMessage(contentBytes),
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeAssistantTextWithUsage returns a JSONL line for an assistant text message with token usage.
func makeAssistantTextWithUsage(text string, inputTokens, outputTokens int) string {
	content := []map[string]any{
		{
			"type": "text",
			"text": text,
		},
	}
	contentBytes, _ := json.Marshal(content)
	msg := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":    "assistant",
			"content": json.RawMessage(contentBytes),
			"usage": map[string]any{
				"input_tokens":  inputTokens,
				"output_tokens": outputTokens,
			},
		},
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// makeResultMessage returns a JSONL line for a result message.
func makeResultMessage(subtype string) string {
	msg := map[string]any{
		"type":    "result",
		"subtype": subtype,
	}
	b, _ := json.Marshal(msg)
	return string(b)
}

// newParseState creates a SessionParseState suitable for parser tests.
func newParseState() *SessionParseState {
	return &SessionParseState{
		ActiveTaskAgents: make(map[string]string),
	}
}

// mustParseOneLine is a helper that calls parseLine and asserts exactly one event is returned.
func mustParseOneLine(t *testing.T, s *SessionParseState, line string) Event {
	t.Helper()
	events := s.parseLine(line)
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d for line: %s", len(events), line)
	}
	return events[0]
}
