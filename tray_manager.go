package main

import (
	_ "embed"
	"fmt"
	"log/slog"

	"fyne.io/systray"
)

//go:embed assets/tray_icon.png
var trayIcon []byte

// menuItem is the interface TrayManager uses to interact with a single menu entry.
// The real implementation wraps *systray.MenuItem; tests inject fake ones with
// pre-wired channels so we never touch native OS code.
type menuItem interface {
	ClickedCh() <-chan struct{}
	Check()
	Uncheck()
	AddSubItem(title, tooltip string) menuItem
}

// realMenuItem wraps *systray.MenuItem and satisfies menuItem.
type realMenuItem struct {
	mi *systray.MenuItem
}

func (r *realMenuItem) ClickedCh() <-chan struct{} { return r.mi.ClickedCh }
func (r *realMenuItem) Check()                      { r.mi.Check() }
func (r *realMenuItem) Uncheck()                    { r.mi.Uncheck() }
func (r *realMenuItem) AddSubItem(title, tooltip string) menuItem {
	return &realMenuItem{mi: r.mi.AddSubMenuItem(title, tooltip)}
}

// trayBackend abstracts systray package-level calls so tests can inject a fake
// without spinning up a real OS menu bar icon.
type trayBackend interface {
	// RunWithExternalLoop registers onReady/onExit and returns start/end functions.
	RunWithExternalLoop(onReady, onExit func()) (start, end func())
	// SetTemplateIcon sets the menubar icon (monochrome, adapts to light/dark).
	SetTemplateIcon(iconBytes []byte)
	// SetRemovalAllowed enables Cmd+drag management by Bartender/ICE.
	SetRemovalAllowed(allowed bool)
	// SetTitle sets the text displayed in the menubar (macOS).
	SetTitle(title string)
	// SetTooltip updates the icon tooltip text.
	SetTooltip(tooltip string)
	// AddMenuItem adds a top-level menu item and returns it.
	AddMenuItem(title, tooltip string) menuItem
	// AddSeparator adds a separator bar to the menu.
	AddSeparator()
}

// realTrayBackend delegates to the fyne.io/systray package.
type realTrayBackend struct{}

func (realTrayBackend) RunWithExternalLoop(onReady, onExit func()) (start, end func()) {
	return systray.RunWithExternalLoop(onReady, onExit)
}

func (realTrayBackend) SetTemplateIcon(iconBytes []byte) {
	systray.SetTemplateIcon(iconBytes, iconBytes)
}

func (realTrayBackend) SetRemovalAllowed(allowed bool) {
	systray.SetRemovalAllowed(allowed)
}

func (realTrayBackend) SetTitle(title string) {
	systray.SetTitle(title)
}

func (realTrayBackend) SetTooltip(tooltip string) {
	systray.SetTooltip(tooltip)
}

func (realTrayBackend) AddMenuItem(title, tooltip string) menuItem {
	return &realMenuItem{mi: systray.AddMenuItem(title, tooltip)}
}

func (realTrayBackend) AddSeparator() {
	systray.AddSeparator()
}

// TrayManager manages the system tray icon, tooltip, and menu for Claude Gym.
// It wires profile selection, config reload, and quit into the menubar icon.
type TrayManager struct {
	cfg     *HealthConfig
	backend trayBackend

	onReloadFn     func()
	onQuitFn       func()
	onShowWindowFn func()

	// menu items; populated by onReady
	mShowWindow menuItem
	mReload     menuItem
	mQuit       menuItem
	mGentle     menuItem
	mModerate   menuItem
	mActive     menuItem
}

// NewTrayManager creates a TrayManager backed by the real OS systray.
// Use this in main; callbacks and config are set by Init().
func NewTrayManager() *TrayManager {
	return newTrayManager(realTrayBackend{})
}

// newTrayManager creates a TrayManager with the given backend (injectable for tests).
func newTrayManager(backend trayBackend) *TrayManager {
	return &TrayManager{
		backend: backend,
	}
}

// Init configures the tray manager and returns start/end functions to control the tray lifecycle.
//
// start() makes the tray icon appear; end() tears it down cleanly.
// Both functions are safe to defer — end() is idempotent.
//
// Caller is responsible for calling start() after Raylib has claimed the main OS thread
// (per D1: systray+Raylib coexistence — Raylib init first, then systray start).
func (t *TrayManager) Init(cfg *HealthConfig, onReload func(), onQuit func(), onShowWindow func()) (start, end func()) {
	t.cfg = cfg
	t.onReloadFn = onReload
	t.onQuitFn = onQuit
	t.onShowWindowFn = onShowWindow

	start, end = t.backend.RunWithExternalLoop(t.onReady, func() {
		// systray exit cleanup — nothing needed here
	})
	return start, end
}

// onReady is called by systray (via the backend) when the tray is ready to receive menu items.
// Runs in a goroutine managed by systray — all AddMenuItem calls are safe here.
func (t *TrayManager) onReady() {
	slog.Info("tray: onReady fired", "iconBytes", len(trayIcon))
	t.backend.SetTemplateIcon(trayIcon)
	t.backend.SetRemovalAllowed(true)
	t.backend.SetTooltip("Claude Gym — loading…")

	// Show Window
	t.mShowWindow = t.backend.AddMenuItem("Show Window", "Open the Claude Gym window")

	t.backend.AddSeparator()

	// Profile submenu
	mProfile := t.backend.AddMenuItem("Profile", "Select exercise intensity profile")
	t.mGentle = mProfile.AddSubItem("Gentle", "Gentle: 30 min microbreaks, 90 min full exercise")
	t.mModerate = mProfile.AddSubItem("Moderate", "Moderate: 25 min microbreaks, 75 min full exercise")
	t.mActive = mProfile.AddSubItem("Active", "Active: 20 min microbreaks, 60 min full exercise")

	// Apply checkmarks based on current profile
	t.syncProfileCheckmarks()

	t.backend.AddSeparator()

	// Reload Config
	t.mReload = t.backend.AddMenuItem("Reload Config", "Re-read config file from disk")

	t.backend.AddSeparator()

	// Quit
	t.mQuit = t.backend.AddMenuItem("Quit Claude Gym", "Exit the application")

	// Goroutine to listen for menu clicks
	go t.listenMenuClicks()
}

// listenMenuClicks blocks, waiting for menu item clicks and dispatching them.
func (t *TrayManager) listenMenuClicks() {
	for {
		select {
		case _, ok := <-t.mShowWindow.ClickedCh():
			if !ok {
				return
			}
			slog.Info("tray: Show Window clicked")
			if t.onShowWindowFn != nil {
				t.onShowWindowFn()
			}

		case _, ok := <-t.mGentle.ClickedCh():
			if !ok {
				return
			}
			t.setProfile("gentle")

		case _, ok := <-t.mModerate.ClickedCh():
			if !ok {
				return
			}
			t.setProfile("moderate")

		case _, ok := <-t.mActive.ClickedCh():
			if !ok {
				return
			}
			t.setProfile("active")

		case _, ok := <-t.mReload.ClickedCh():
			if !ok {
				return
			}
			slog.Info("tray: Reload Config clicked")
			if t.onReloadFn != nil {
				t.onReloadFn()
			}

		case _, ok := <-t.mQuit.ClickedCh():
			if !ok {
				return
			}
			slog.Info("tray: Quit clicked")
			if t.onQuitFn != nil {
				t.onQuitFn()
			}
		}
	}
}

// setProfile writes the new profile to the config and triggers a reload callback.
func (t *TrayManager) setProfile(profile string) {
	if t.cfg == nil {
		return
	}
	slog.Info("tray: profile selected", "profile", profile)
	t.cfg.Profile = profile
	if err := t.cfg.Save(); err != nil {
		slog.Warn("tray: failed to save profile to disk", "profile", profile, "error", err)
	}
	t.syncProfileCheckmarks()
	if t.onReloadFn != nil {
		t.onReloadFn()
	}
}

// syncProfileCheckmarks updates checkmarks so only the active profile shows a tick.
func (t *TrayManager) syncProfileCheckmarks() {
	if t.mGentle == nil || t.mModerate == nil || t.mActive == nil {
		return
	}
	profile := ""
	if t.cfg != nil {
		profile = t.cfg.Profile
	}

	if profile == "gentle" {
		t.mGentle.Check()
	} else {
		t.mGentle.Uncheck()
	}
	if profile == "moderate" {
		t.mModerate.Check()
	} else {
		t.mModerate.Uncheck()
	}
	if profile == "active" {
		t.mActive.Check()
	} else {
		t.mActive.Uncheck()
	}
}

// UpdateTooltip refreshes the tray icon tooltip with current activity and log stats.
// Safe to call from any goroutine.
func (t *TrayManager) UpdateTooltip(snapshot ActivitySnapshot, log *ExerciseLog) {
	var tooltip string

	if snapshot.AllSessionsBusy {
		tooltip = fmt.Sprintf("Claude Gym — Claude is working (%.0fs), you're free!",
			snapshot.BusyDuration.Seconds())
	} else {
		tooltip = fmt.Sprintf("Claude Gym — sitting %.0fm, working %.0fm",
			snapshot.SittingDuration.Minutes(),
			snapshot.WorkingDuration.Minutes())
	}

	if log != nil {
		today := log.TodayEntries()
		if len(today) > 0 {
			tooltip += fmt.Sprintf(" | %d exercises today", len(today))
		}
	}

	t.backend.SetTooltip(tooltip)
}
