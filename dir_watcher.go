package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/fsnotify/fsnotify"
)

// DirWatcher watches a base directory and all immediate subdirectories for
// *.jsonl file changes. It emits file paths on the Changes channel.
type DirWatcher struct {
	watcher *fsnotify.Watcher
	baseDir string
	Changes chan string // file paths that changed, buffered 64
	done    chan struct{}
}

// NewDirWatcher creates a new DirWatcher for the given base directory.
// Call Start() to begin watching.
func NewDirWatcher(baseDir string) *DirWatcher {
	return &DirWatcher{
		baseDir: baseDir,
		Changes: make(chan string, 64),
		done:    make(chan struct{}),
	}
}

// Start begins watching baseDir and all existing immediate subdirectories.
// Returns an error if baseDir does not exist or the watcher cannot be created.
func (dw *DirWatcher) Start() error {
	// Verify baseDir exists
	if _, err := os.Stat(dw.baseDir); err != nil {
		if os.IsNotExist(err) {
			return err
		}
		return err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	dw.watcher = w

	// Watch the base directory itself (to detect new subdirectories)
	if err := w.Add(dw.baseDir); err != nil {
		w.Close()
		return err
	}

	// Watch all existing immediate subdirectories
	entries, err := os.ReadDir(dw.baseDir)
	if err != nil {
		w.Close()
		return err
	}
	subdirCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			subdir := filepath.Join(dw.baseDir, entry.Name())
			if err := w.Add(subdir); err != nil {
				slog.Warn("dir_watcher: could not watch subdir", "path", subdir, "err", err)
			} else {
				subdirCount++
			}
		}
	}
	slog.Info("dir_watcher: started", "baseDir", dw.baseDir, "existingSubdirs", subdirCount)

	go dw.run()
	return nil
}

// run is the main event loop goroutine.
func (dw *DirWatcher) run() {
	defer close(dw.Changes)

	for {
		select {
		case <-dw.done:
			return

		case event, ok := <-dw.watcher.Events:
			if !ok {
				return
			}
			dw.handleEvent(event)

		case err, ok := <-dw.watcher.Errors:
			if !ok {
				return
			}
			slog.Error("dir_watcher: fsnotify error", "err", err)
		}
	}
}

// handleEvent processes a single fsnotify event.
func (dw *DirWatcher) handleEvent(event fsnotify.Event) {
	path := event.Name

	// Check if this is a Create event for a directory — dynamically add a watch
	if event.Has(fsnotify.Create) {
		info, err := os.Stat(path)
		if err == nil && info.IsDir() {
			// Only add watches for immediate subdirectories of baseDir
			parent := filepath.Dir(path)
			if parent == dw.baseDir {
				slog.Info("dir_watcher: new project directory detected", "name", filepath.Base(path))
				if err := dw.watcher.Add(path); err != nil {
					slog.Warn("dir_watcher: could not watch new subdir", "path", path, "err", err)
				}
			}
			return
		}
	}

	// Only process Create and Write events for files
	if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Write) {
		return
	}

	// Only process *.jsonl files
	if !strings.HasSuffix(path, ".jsonl") {
		return
	}

	// Skip agent-* prefixed files
	base := filepath.Base(path)
	if strings.HasPrefix(base, "agent-") {
		return
	}

	// Log new session files vs updates to existing ones.
	if event.Has(fsnotify.Create) {
		slog.Info("dir_watcher: new session file", "file", base, "dir", filepath.Base(filepath.Dir(path)))
	} else {
		slog.Debug("dir_watcher: session file updated", "file", base)
	}

	// Send path to channel; drop if full (non-blocking)
	select {
	case dw.Changes <- path:
	default:
		slog.Warn("dir_watcher: Changes channel full, dropping notification", "path", path)
	}
}

// Stop closes the underlying fsnotify watcher and signals the goroutine to exit.
func (dw *DirWatcher) Stop() {
	if dw.watcher != nil {
		dw.watcher.Close()
	}
	select {
	case <-dw.done:
		// already closed
	default:
		close(dw.done)
	}
}
