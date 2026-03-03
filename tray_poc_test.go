//go:build poc

package main

import (
	"fmt"
	"testing"
	"time"

	"fyne.io/systray"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// TestSystrayRaylibCoexistence is a proof-of-concept that systray and Raylib
// can run in the same process on macOS without crashing.
//
// Run with: go test -tags poc -run TestSystrayRaylibCoexistence -v -timeout 30s
//
// This test:
// 1. Calls systray.RunWithExternalLoop() to get start/end functions
// 2. Inits a Raylib window
// 3. Calls start() to activate the tray
// 4. Runs ~10 frames of the Raylib loop
// 5. Calls end() and closes window
//
// Success: exit code 0, no crash
// Failure: panic, hang, or SIGABRT from conflicting Cocoa event loops
//
// RESULT (2026-03-03): This test HANGS because Go test goroutines don't run
// on the main OS thread. Both GLFW and Cocoa need it. See cmd/tray_poc/ for
// a standalone main()-based PoC that PASSES — systray+Raylib coexist on macOS.
//
// Decision: systray+Raylib coexist: YES (proven via cmd/tray_poc).
func TestSystrayRaylibCoexistence(t *testing.T) {
	// Get start/end functions from systray
	start, end := systray.RunWithExternalLoop(func() {
		systray.SetTitle("CG")
		systray.SetTooltip("Claude Gym PoC")
	}, func() {
		// cleanup
	})

	// Init Raylib window
	rl.InitWindow(320, 200, "systray+Raylib PoC")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)

	// Start systray after Raylib init (Raylib claims main thread via GLFW first)
	start()
	defer end()

	// Run a few frames
	for i := 0; i < 10 && !rl.WindowShouldClose(); i++ {
		rl.BeginDrawing()
		rl.ClearBackground(rl.RayWhite)
		rl.DrawText(fmt.Sprintf("Frame %d", i), 10, 10, 20, rl.DarkGray)
		rl.EndDrawing()
		time.Sleep(50 * time.Millisecond) // slow down so we can see it
	}

	t.Log("PoC passed: systray + Raylib coexisted without crash")
}
