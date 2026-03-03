package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func init() {
	// Both GLFW (Raylib) and Cocoa (systray) need the main OS thread on macOS.
	// Lock the main goroutine to it before either library touches it.
	runtime.LockOSThread()
}

const (
	screenWidth  = 320
	screenHeight = 200
	windowScale  = 2
	windowTitle  = "Claude Gym"
)

// AppState tracks minimal state for Claude Gym
type AppState struct {
	IsActive         bool
	LastActivityTime float32
}

func NewAppState() *AppState {
	return &AppState{}
}

func (s *AppState) Update(dt float32) {
	if s.IsActive {
		s.LastActivityTime += dt
		if s.LastActivityTime > 60.0 {
			s.IsActive = false
		}
	}
}

func (s *AppState) HandleEvent(event Event) {
	if event.Type != EventIdle {
		s.LastActivityTime = 0
		s.IsActive = true
	}
}

// getScaledDestRect calculates destination rectangle that maintains aspect ratio
func getScaledDestRect() rl.Rectangle {
	windowW := float32(rl.GetScreenWidth())
	windowH := float32(rl.GetScreenHeight())

	scaleX := windowW / float32(screenWidth)
	scaleY := windowH / float32(screenHeight)
	scale := scaleX
	if scaleY < scaleX {
		scale = scaleY
	}

	scaledW := float32(screenWidth) * scale
	scaledH := float32(screenHeight) * scale
	offsetX := (windowW - scaledW) / 2
	offsetY := (windowH - scaledH) / 2

	return rl.Rectangle{X: offsetX, Y: offsetY, Width: scaledW, Height: scaledH}
}

func printUsage() {
	fmt.Println(`Claude Gym - Exercise Reminder for Claude Code Users

Usage:
  cgym                    Watch all Claude Code sessions across all projects
  cgym replay <file>      Replay an existing conversation JSONL file

Options:
  -v, --verbose         Enable debug logging
  -s, --speed <ms>      Replay speed in milliseconds (default: 200)
  -h, --help            Show this help message`)
}

func main() {
	// Load config early so we can init the logger with the correct debug flag
	config := LoadConfig("config.json")

	// Strip -v flag from args before parsing subcommands.
	var filteredArgs []string
	verbose := false
	for _, a := range os.Args[1:] {
		if a == "-v" || a == "--verbose" {
			verbose = true
		} else {
			filteredArgs = append(filteredArgs, a)
		}
	}
	InitLogger(config.Debug || verbose)

	var err error
	var events chan Event
	var statusSynthesizer *StatusSynthesizer
	var sm *SessionManager // started later, after window init

	args := filteredArgs

	// isLiveMode tracks whether we're in live (multi-session) mode vs replay mode.
	isLiveMode := false

	if len(args) == 0 {
		homeDir, _ := os.UserHomeDir()
		baseDir := filepath.Join(homeDir, ".claude", "projects")
		// Create the projects directory if it doesn't exist yet (new user who
		// hasn't run Claude Code before).
		if err := os.MkdirAll(baseDir, 0o755); err != nil {
			slog.Error("failed to create projects directory", "error", err)
			os.Exit(1)
		}
		sm = NewSessionManager(baseDir)
		events = sm.Events
		statusSynthesizer = sm.Status
		isLiveMode = true
		slog.Info("watching all sessions", "dir", baseDir)
	} else {
		switch args[0] {
		case "-h", "--help", "help":
			printUsage()
			os.Exit(0)

		case "replay":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "Error: replay requires a file path")
				printUsage()
				os.Exit(1)
			}
			filePath := args[1]
			watcher := NewReplayWatcher()

			for i := 2; i < len(args); i++ {
				if args[i] == "-s" || args[i] == "--speed" {
					if i+1 < len(args) {
						var speed int
						fmt.Sscanf(args[i+1], "%d", &speed)
						if speed > 0 {
							watcher.ReplaySpeed = time.Duration(speed) * time.Millisecond
						}
					}
				}
			}

			err = watcher.StartReplay(filePath)
			if err != nil {
				slog.Error("startup failed", "error", err)
				os.Exit(1)
			}
			events = watcher.Events
			slog.Info("replaying", "file", watcher.FilePath)

		case "studio":
			runStudio()
			os.Exit(0)

		default:
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n", args[0])
			printUsage()
			os.Exit(1)
		}
	}

	// Init window visible first — macOS needs a visible window to fully activate
	// the Cocoa app, which is required for NSStatusItem (tray icon) to register.
	// We hide the window immediately after init in live mode.
	rl.SetConfigFlags(rl.FlagWindowResizable)
	rl.InitWindow(screenWidth*windowScale, screenHeight*windowScale, windowTitle)
	defer rl.CloseWindow()

	// Hide the window now that Cocoa is activated. Tray icon is the main UI;
	// the Raylib window only shows when a break is triggered (D6).
	if isLiveMode {
		rl.SetWindowState(rl.FlagWindowHidden)
	}

	rl.SetExitKey(0) // Disable Esc closing the window — we use Esc for menu navigation
	rl.SetTargetFPS(60)

	target := rl.LoadRenderTexture(screenWidth, screenHeight)
	defer rl.UnloadRenderTexture(target)

	renderer := NewRenderer(config)
	animations := NewAnimationSystem()
	appState := NewAppState()

	// Load exercises
	exercisePath := getAssetPath("../exercises.json")
	exercises, exErr := LoadExercises(exercisePath)
	if exErr != nil {
		// Try current directory
		exercises, exErr = LoadExercises("exercises.json")
		if exErr != nil {
			slog.Warn("failed to load exercises, using defaults", "error", exErr)
			exercises = []ExerciseConfig{
				{Name: "Chair Dips", AnimRow: 3, Reps: "10 reps"},
				{Name: "Arm Circles", AnimRow: 4, Reps: "20 forward + 20 backward"},
			}
		}
	}

	menuState := NewMenuState(exercises)
	exerciseLog := LoadExerciseLog()
	menuState.ExerciseLog = exerciseLog

	// Health companion components — live mode only.
	var cfg *HealthConfig
	var tracker *ActivityTracker
	var picker *ExercisePicker
	var notifier *Notifier
	var trayManager *TrayManager
	var quitRequested atomic.Bool
	var showWindowRequested atomic.Bool

	if isLiveMode {
		var cfgErr error
		cfg, cfgErr = LoadHealthConfig()
		if cfgErr != nil {
			slog.Warn("health_config: load failed, using defaults", "error", cfgErr)
			defaults := DefaultHealthConfig()
			cfg = &defaults
		}

		idleDetector := NewIdleDetector()
		tracker = NewActivityTracker(idleDetector, statusSynthesizer)
		picker = NewExercisePicker(exercises)
		notifier = NewNotifier(cfg)

		onReload := func() {
			if reloadErr := cfg.Reload(); reloadErr != nil {
				slog.Warn("tray: config reload failed", "error", reloadErr)
			}
			slog.Info("tray: config reloaded", "profile", cfg.Profile)
		}

		onQuit := func() {
			slog.Info("tray: quit requested")
			quitRequested.Store(true)
		}

		onShowWindow := func() {
			showWindowRequested.Store(true)
		}

		trayManager = NewTrayManager()
		start, end := trayManager.Init(cfg, onReload, onQuit, onShowWindow)
		slog.Info("tray: calling start()")
		start()
		defer end()
		slog.Info("tray: start() returned")

		slog.Info("health companion initialised", "profile", cfg.Profile)
	}

	// Start SessionManager now — after window init and right before the game
	// loop so the consumer is ready to drain events immediately. Starting
	// earlier causes events to pile up in the channel with no reader.
	if sm != nil {
		if err := sm.Start(); err != nil {
			slog.Error("failed to start session manager", "error", err)
			os.Exit(1)
		}
	}

	// prevMode tracks the previous frame's menu mode to detect transitions.
	prevMode := menuState.Mode

	// lastTooltipUpdate throttles tooltip refreshes to once every 5 seconds.
	var lastTooltipUpdate time.Time

	for !rl.WindowShouldClose() {
		// Check for quit requested from tray goroutine (Fix 1: safe cross-goroutine quit).
		if quitRequested.Load() {
			break
		}
		// Check for show window requested from tray menu.
		if showWindowRequested.CompareAndSwap(true, false) {
			rl.ClearWindowState(rl.FlagWindowHidden)
			rl.ClearWindowState(rl.FlagWindowUnfocused)
			slog.Info("tray: show window")
		}
		dt := rl.GetFrameTime()

		// Drain all pending events this frame. Producers (JSONL replay, file
		// watcher) can burst hundreds of events at once, so we consume everything
		// available rather than just one per frame.
	drain:
		for {
			select {
			case event := <-events:
				appState.HandleEvent(event)
				menuState.HandleEvent(event, animations)
			default:
				break drain
			}
		}

		// Poll synthesized status for activity tracking (multi-session mode only).
		if statusSynthesizer != nil {
			status := statusSynthesizer.Snapshot()
			if status.ActiveSessions > 0 {
				appState.IsActive = true
				appState.LastActivityTime = 0
			}
		}

		// Health companion update — live mode only.
		if isLiveMode && tracker != nil {
			tracker.Update(dt)

			// Day rollover: reset daily exercise picker state.
			if tracker.DayChanged() {
				picker.ResetDaily()
			}

			// Evaluate break scheduler only when idle — don't interrupt an open menu.
			if menuState.Mode == ModeIdle {
				decision := EvaluateBreak(tracker.Snapshot(), *cfg, time.Now())

				if decision.Type != BreakNone {
					slog.Info("break triggered", "type", decision.Type, "reason", decision.Reason)
					tracker.StartBreak()
					exercise := picker.Pick(decision.Type, cfg.Profile)
					if notifyErr := notifier.AlertBreak("Claude Gym", exercise.BubbleText()); notifyErr != nil {
						slog.Warn("notifier: alert failed", "error", notifyErr)
					}
					rl.ClearWindowState(rl.FlagWindowHidden)
					rl.ClearWindowState(rl.FlagWindowUnfocused)
					menuState.TriggerBreak(decision.Type, exercise, animations)
				}
			}

			// Detect mode transitions.
			currentMode := menuState.Mode
			if prevMode == ModeSummary && currentMode == ModeIdle {
				// Exercise round completed: record break and hide window.
				tracker.RecordBreak(menuState.LastBreakType)
				rl.SetWindowState(rl.FlagWindowHidden)
				slog.Info("break completed", "type", menuState.LastBreakType)
			} else if prevMode == ModePrompting && currentMode == ModeIdle {
				if menuState.WasAutoDismissed {
					// Auto-dismiss: Claude stopped being busy, not the user's choice.
					// Clear break state without starting the dismiss cooldown.
					menuState.WasAutoDismissed = false
					tracker.CancelBreak()
					rl.SetWindowState(rl.FlagWindowHidden)
					slog.Info("break auto-dismissed (no cooldown)")
				} else {
					// Manual dismiss (N/Esc): record dismiss and apply cooldown.
					tracker.RecordDismiss()
					rl.SetWindowState(rl.FlagWindowHidden)
					slog.Info("break dismissed")
				}
			}

			// Update tray tooltip at most once every 5 seconds to avoid OS overhead.
			if time.Since(lastTooltipUpdate) > 5*time.Second {
				trayManager.UpdateTooltip(tracker.Snapshot(), exerciseLog)
				lastTooltipUpdate = time.Now()
			}
		}

		// Handle input — menu takes priority
		menuState.HandleInput(animations)

		// Update systems
		animations.Update(dt)
		appState.Update(dt)
		menuState.Update(dt, animations)
		renderer.UpdateTimer(dt)

		// Sync cat alert state to renderer
		renderer.CatAlert = menuState.CatAlert
		renderer.CatAlertText = menuState.CatAlertText
		renderer.CatPaused = menuState.Mode == ModePaused

		// Render to texture at native resolution
		rl.BeginTextureMode(target)
		rl.ClearBackground(rl.Color{R: 24, G: 20, B: 37, A: 255})
		renderer.Draw(animations.GetState(), menuState)
		rl.EndTextureMode()

		// Draw scaled texture to window
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)

		sourceRec := rl.Rectangle{X: 0, Y: float32(screenHeight), Width: float32(screenWidth), Height: -float32(screenHeight)}
		destRec := getScaledDestRect()
		rl.DrawTexturePro(target.Texture, sourceRec, destRec, rl.Vector2{}, 0, rl.White)

		rl.EndDrawing()

		// Track previous mode for transition detection next frame.
		prevMode = menuState.Mode
	}
}
