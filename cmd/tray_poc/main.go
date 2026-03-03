// Proof-of-concept: can systray and Raylib coexist in one process on macOS?
//
// Build:  go build -o tray_poc ./cmd/tray_poc
// Run:    ./tray_poc
//
// Success: window renders 10 frames, tray icon appears briefly, clean exit.
// Failure: crash, hang, or SIGABRT from Cocoa thread conflicts.
package main

import (
	"fmt"
	"runtime"
	"time"

	"fyne.io/systray"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func init() {
	// Both GLFW (Raylib) and Cocoa (systray) need the main OS thread on macOS.
	// Lock the main goroutine to it before either library touches it.
	runtime.LockOSThread()
}

func main() {
	// Step 1: Init Raylib first — it claims the main thread via GLFW.
	rl.InitWindow(320, 200, "systray+Raylib PoC")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)

	// Step 2: Get systray start/end functions (non-blocking).
	start, end := systray.RunWithExternalLoop(func() {
		systray.SetTitle("CG")
		systray.SetTooltip("Claude Gym PoC — systray+Raylib coexistence test")
		mQuit := systray.AddMenuItem("Quit", "Quit the PoC")
		go func() {
			<-mQuit.ClickedCh
			rl.CloseWindow()
		}()
	}, func() {
		// cleanup on systray exit
	})

	// Step 3: Start systray after Raylib owns the main thread.
	start()
	defer end()

	fmt.Println("PoC running: Raylib window + systray icon active")
	fmt.Println("Watch for tray icon (CG) in the menubar")
	fmt.Println("Window will close after 10 frames (~500ms)")

	// Step 4: Run a few frames of the game loop.
	for i := 0; i < 10 && !rl.WindowShouldClose(); i++ {
		rl.BeginDrawing()
		rl.ClearBackground(rl.RayWhite)
		rl.DrawText(fmt.Sprintf("Frame %d/10", i+1), 10, 10, 20, rl.DarkGray)
		rl.DrawText("systray+Raylib PoC", 10, 40, 16, rl.Gray)
		rl.DrawText("Check menubar for 'CG' icon", 10, 65, 14, rl.LightGray)
		rl.EndDrawing()
		time.Sleep(50 * time.Millisecond)
	}

	fmt.Println("PoC completed successfully — systray+Raylib coexisted without crash")
}
