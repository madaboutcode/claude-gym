package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// waitForPath waits up to timeout for the given path to appear on ch.
// Returns true if the path was received, false on timeout.
func waitForPath(ch chan string, want string, timeout time.Duration) bool {
	deadline := time.After(timeout)
	for {
		select {
		case got, ok := <-ch:
			if !ok {
				return false
			}
			if got == want {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// drainNoEvent reads from ch for the given duration and returns true if
// nothing was received (i.e., no event was emitted).
func drainNoEvent(ch chan string, duration time.Duration) bool {
	select {
	case _, ok := <-ch:
		if !ok {
			return true // channel closed, nothing meaningful received
		}
		return false // something was received — event was emitted
	case <-time.After(duration):
		return true // timeout with no event
	}
}

// TestDirWatcher_DetectsNewFile verifies FILE_DETECTION guarantee:
// Creating a .jsonl file in a watched subdirectory emits the path on Changes.
func TestDirWatcher_DetectsNewFile(t *testing.T) {
	base := t.TempDir()

	// Create a subdir first, then start watching
	subdir := filepath.Join(base, "project-abc")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	dw := NewDirWatcher(base)
	if err := dw.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer dw.Stop()

	// Create a .jsonl file in the subdir
	targetFile := filepath.Join(subdir, "session-001.jsonl")
	if err := os.WriteFile(targetFile, []byte(`{"type":"system"}`+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// GUARANTEE: FILE_DETECTION — path received on Changes channel
	if !waitForPath(dw.Changes, targetFile, 2*time.Second) {
		t.Errorf("FILE_DETECTION: expected %q on Changes channel, got nothing within timeout", targetFile)
	}
}

// TestDirWatcher_DetectsModification verifies that writing to an existing
// .jsonl file emits the path on Changes.
func TestDirWatcher_DetectsModification(t *testing.T) {
	base := t.TempDir()

	subdir := filepath.Join(base, "project-mod")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Create the file before starting the watcher
	targetFile := filepath.Join(subdir, "session-mod.jsonl")
	if err := os.WriteFile(targetFile, []byte(`{"type":"system"}`+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	dw := NewDirWatcher(base)
	if err := dw.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer dw.Stop()

	// Modify the file after the watcher is running
	f, err := os.OpenFile(targetFile, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	_, err = f.WriteString(`{"type":"user"}` + "\n")
	f.Close()
	if err != nil {
		t.Fatalf("WriteString: %v", err)
	}

	// Modification should appear on Changes channel
	if !waitForPath(dw.Changes, targetFile, 2*time.Second) {
		t.Errorf("expected %q on Changes channel after modification, got nothing within timeout", targetFile)
	}
}

// TestDirWatcher_FiltersAgentFiles verifies AGENT_FILTER guarantee:
// Files prefixed with "agent-" must NOT appear on Changes.
func TestDirWatcher_FiltersAgentFiles(t *testing.T) {
	base := t.TempDir()

	subdir := filepath.Join(base, "project-agent")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	dw := NewDirWatcher(base)
	if err := dw.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer dw.Stop()

	// Create an agent- prefixed file
	agentFile := filepath.Join(subdir, "agent-abc123.jsonl")
	if err := os.WriteFile(agentFile, []byte(`{"type":"system"}`+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// GUARANTEE: AGENT_FILTER — no event for agent-* files
	if !drainNoEvent(dw.Changes, 500*time.Millisecond) {
		t.Errorf("AGENT_FILTER: received unexpected event for agent-* file %q", agentFile)
	}
}

// TestDirWatcher_FiltersNonJsonl verifies that non-.jsonl files do not
// appear on the Changes channel.
func TestDirWatcher_FiltersNonJsonl(t *testing.T) {
	base := t.TempDir()

	subdir := filepath.Join(base, "project-txt")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	dw := NewDirWatcher(base)
	if err := dw.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer dw.Stop()

	// Create a .txt file — should be ignored
	txtFile := filepath.Join(subdir, "notes.txt")
	if err := os.WriteFile(txtFile, []byte("some text\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// No event expected for .txt file
	if !drainNoEvent(dw.Changes, 500*time.Millisecond) {
		t.Errorf("received unexpected event for non-.jsonl file %q", txtFile)
	}
}

// TestDirWatcher_NewSubdir verifies NEW_SUBDIR guarantee:
// A subdirectory created after Start() is dynamically watched, so .jsonl
// files created within it appear on Changes.
func TestDirWatcher_NewSubdir(t *testing.T) {
	base := t.TempDir()

	dw := NewDirWatcher(base)
	if err := dw.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer dw.Stop()

	// Create a new subdirectory AFTER the watcher has started
	newSubdir := filepath.Join(base, "project-new")
	if err := os.Mkdir(newSubdir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Give fsnotify time to process the Create event and add the new watch
	time.Sleep(50 * time.Millisecond)

	// Now create a .jsonl file in the new subdir
	targetFile := filepath.Join(newSubdir, "session-new.jsonl")
	if err := os.WriteFile(targetFile, []byte(`{"type":"system"}`+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// GUARANTEE: NEW_SUBDIR — watches added dynamically for new dirs
	if !waitForPath(dw.Changes, targetFile, 2*time.Second) {
		t.Errorf("NEW_SUBDIR: expected %q on Changes channel after creating file in new subdir, got nothing within timeout", targetFile)
	}
}

// TestDirWatcher_StartFailsIfBaseDirMissing verifies that Start() returns
// an error when the base directory does not exist.
func TestDirWatcher_StartFailsIfBaseDirMissing(t *testing.T) {
	dw := NewDirWatcher("/tmp/this-path-does-not-exist-claude-gym-test")
	err := dw.Start()
	if err == nil {
		dw.Stop()
		t.Error("expected Start() to return error when baseDir does not exist, got nil")
	}
}
