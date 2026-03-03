package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeMenuItem is a test double for menuItem.
// It holds a real channel so tests can simulate user clicks by sending to clickedCh.
// It records Check/Uncheck calls so tests can assert correct checkmark state.
type fakeMenuItem struct {
	clickedCh  chan struct{}
	checked    bool
	checkCount int
	subItems   []*fakeMenuItem
}

func newFakeMenuItem() *fakeMenuItem {
	return &fakeMenuItem{clickedCh: make(chan struct{}, 1)}
}

func (f *fakeMenuItem) ClickedCh() <-chan struct{} { return f.clickedCh }

func (f *fakeMenuItem) Check() {
	f.checked = true
	f.checkCount++
}

func (f *fakeMenuItem) Uncheck() {
	f.checked = false
}

func (f *fakeMenuItem) AddSubItem(title, tooltip string) menuItem {
	sub := newFakeMenuItem()
	f.subItems = append(f.subItems, sub)
	return sub
}

// click simulates a user clicking this menu item.
func (f *fakeMenuItem) click() {
	f.clickedCh <- struct{}{}
}

// fakeTrayBackend is an observable fake for trayBackend.
// It captures top-level AddMenuItem calls in order so tests can reference items by
// index without the indirection of a real OS menu.
type fakeTrayBackend struct {
	startCalled    int
	endCalled      int
	tooltips       []string
	topLevelItems  []*fakeMenuItem
	separatorCount int

	// onReadyFn is called immediately by RunWithExternalLoop (simulating tray ready)
	// so that mReload, mQuit, etc. are populated before tests manipulate them.
	capturedOnReady func()
}

func newFakeTrayBackend() *fakeTrayBackend {
	return &fakeTrayBackend{}
}

func (f *fakeTrayBackend) RunWithExternalLoop(onReady, onExit func()) (start, end func()) {
	// Capture onReady so the test can invoke it (simulating tray ready event).
	f.capturedOnReady = onReady

	start = func() { f.startCalled++ }
	end = func() { f.endCalled++ }
	return start, end
}

func (f *fakeTrayBackend) SetTemplateIcon(iconBytes []byte) {
	// no-op in tests — icon is a display concern
}

func (f *fakeTrayBackend) SetRemovalAllowed(allowed bool) {
	// no-op in tests — macOS-specific display concern
}

func (f *fakeTrayBackend) SetTitle(title string) {
	// no-op in tests — title is a display concern
}

func (f *fakeTrayBackend) SetTooltip(tooltip string) {
	f.tooltips = append(f.tooltips, tooltip)
}

func (f *fakeTrayBackend) AddMenuItem(title, tooltip string) menuItem {
	item := newFakeMenuItem()
	f.topLevelItems = append(f.topLevelItems, item)
	return item
}

func (f *fakeTrayBackend) AddSeparator() {
	f.separatorCount++
}

func (f *fakeTrayBackend) lastTooltip() string {
	if len(f.tooltips) == 0 {
		return ""
	}
	return f.tooltips[len(f.tooltips)-1]
}

// simulateReady triggers the onReady callback (mimics the systray event loop
// calling onReady when the tray icon is live).
func (f *fakeTrayBackend) simulateReady() {
	if f.capturedOnReady != nil {
		f.capturedOnReady()
	}
}

// --- Tests ---

// TestTrayManager_ReloadCallback verifies that clicking "Reload Config" invokes
// the onReload callback exactly once.
// Guarantee: RELOAD_CALLBACK
func TestTrayManager_ReloadCallback(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()

	var reloadCount atomic.Int32
	onReload := func() { reloadCount.Add(1) }

	tm := newTrayManager(backend)
	_, _ = tm.Init(cfg, onReload, nil, nil)

	// Trigger the onReady callback — this populates mReload and starts listenMenuClicks.
	backend.simulateReady()

	// Give listenMenuClicks goroutine time to start.
	time.Sleep(10 * time.Millisecond)

	// Simulate user clicking "Reload Config".
	// [0]=Show Window, [1]=Profile, [2]=Reload Config, [3]=Quit
	// (separators don't create items in our fake)
	if len(backend.topLevelItems) < 3 {
		t.Fatalf("RELOAD_CALLBACK: expected at least 3 top-level menu items, got %d", len(backend.topLevelItems))
	}
	reloadItem := backend.topLevelItems[2]
	reloadItem.click()

	// Wait for the goroutine to process the click.
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) && reloadCount.Load() == 0 {
		time.Sleep(5 * time.Millisecond)
	}

	if reloadCount.Load() != 1 {
		t.Errorf("RELOAD_CALLBACK: expected onReload called 1 time, got %d", reloadCount.Load())
	}
}

// TestTrayManager_QuitCallback verifies that clicking "Quit Claude Gym" invokes
// the onQuit callback exactly once.
func TestTrayManager_QuitCallback(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()

	var quitCount atomic.Int32
	onQuit := func() { quitCount.Add(1) }

	tm := newTrayManager(backend)
	_, _ = tm.Init(cfg, nil, onQuit, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// [0]=Show Window, [1]=Profile, [2]=Reload Config, [3]=Quit
	if len(backend.topLevelItems) < 4 {
		t.Fatalf("QUIT_CALLBACK: expected at least 4 top-level menu items, got %d", len(backend.topLevelItems))
	}
	quitItem := backend.topLevelItems[3]
	quitItem.click()

	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) && quitCount.Load() == 0 {
		time.Sleep(5 * time.Millisecond)
	}

	if quitCount.Load() != 1 {
		t.Errorf("QUIT_CALLBACK: expected onQuit called 1 time, got %d", quitCount.Load())
	}
}

// TestTrayManager_ProfileCheckmarks verifies that the active profile gets a checkmark
// and others are unchecked after onReady runs.
func TestTrayManager_ProfileCheckmarks(t *testing.T) {
	cfg := &HealthConfig{Profile: "moderate"}
	backend := newFakeTrayBackend()
	tm := newTrayManager(backend)
	_, _ = tm.Init(cfg, nil, nil, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// [0]=Show Window, [1]=Profile; Profile has 3 sub-items: Gentle, Moderate, Active
	profileItem := backend.topLevelItems[1]
	if len(profileItem.subItems) < 3 {
		t.Fatalf("PROFILE_CHECKMARKS: expected 3 profile sub-items, got %d", len(profileItem.subItems))
	}

	gentle := profileItem.subItems[0]
	moderate := profileItem.subItems[1]
	active := profileItem.subItems[2]

	if gentle.checked {
		t.Error("PROFILE_CHECKMARKS: Gentle should be unchecked when profile is 'moderate'")
	}
	if !moderate.checked {
		t.Error("PROFILE_CHECKMARKS: Moderate should be checked when profile is 'moderate'")
	}
	if active.checked {
		t.Error("PROFILE_CHECKMARKS: Active should be unchecked when profile is 'moderate'")
	}
}

// TestTrayManager_ProfileClick_UpdatesConfigAndCallsReload verifies that selecting a profile
// from the submenu updates cfg.Profile and calls onReload.
func TestTrayManager_ProfileClick_UpdatesConfigAndCallsReload(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()

	var reloadCount atomic.Int32
	// profileAfterReload captures cfg.Profile inside the onReload callback, which runs
	// in the listenMenuClicks goroutine — safe because the write to cfg.Profile happens
	// before the onReload call in setProfile().
	profileAfterReload := make(chan string, 1)
	onReload := func() {
		reloadCount.Add(1)
		profileAfterReload <- cfg.Profile
	}

	tm := newTrayManager(backend)
	_, _ = tm.Init(cfg, onReload, nil, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// Click "Active" profile sub-item (index 2 under profile item)
	// [0]=Show Window, [1]=Profile
	profileItem := backend.topLevelItems[1]
	activeSubItem := profileItem.subItems[2]
	activeSubItem.click()

	// Wait for onReload to fire (signals that setProfile completed).
	var gotProfile string
	select {
	case gotProfile = <-profileAfterReload:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("PROFILE_CLICK_UPDATES_CONFIG: timed out waiting for onReload callback")
	}

	if gotProfile != "active" {
		t.Errorf("PROFILE_CLICK_UPDATES_CONFIG: expected cfg.Profile to be 'active', got %q", gotProfile)
	}
	if reloadCount.Load() != 1 {
		t.Errorf("PROFILE_CLICK_CALLS_RELOAD: expected onReload called 1 time after profile change, got %d", reloadCount.Load())
	}
}

// TestTrayManager_UpdateTooltip_BusyState verifies that UpdateTooltip sets the expected text
// when all sessions are busy (user is free).
func TestTrayManager_UpdateTooltip_BusyState(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()
	tm := newTrayManager(backend)
	tm.cfg = cfg

	snapshot := ActivitySnapshot{
		AllSessionsBusy: true,
		BusyDuration:    45 * time.Second,
	}

	tm.UpdateTooltip(snapshot, nil)

	tooltip := backend.lastTooltip()
	if tooltip == "" {
		t.Fatal("UPDATE_TOOLTIP_BUSY: expected non-empty tooltip")
	}
	// Tooltip should contain key indicators of the busy state and duration.
	checks := []struct {
		substr string
		label  string
	}{
		{"Claude Gym", "app name"},
		{"45s", "busy duration"},
		{"free", "free indicator"},
	}
	for _, c := range checks {
		if !strings.Contains(tooltip, c.substr) {
			t.Errorf("UPDATE_TOOLTIP_BUSY: tooltip missing %s: want substring %q in %q", c.label, c.substr, tooltip)
		}
	}
}

// TestTrayManager_UpdateTooltip_IdleState verifies tooltip text when user is at desk but sessions are idle.
func TestTrayManager_UpdateTooltip_IdleState(t *testing.T) {
	backend := newFakeTrayBackend()
	tm := newTrayManager(backend)

	snapshot := ActivitySnapshot{
		AllSessionsBusy: false,
		SittingDuration: 30 * time.Minute,
		WorkingDuration: 15 * time.Minute,
	}

	tm.UpdateTooltip(snapshot, nil)

	tooltip := backend.lastTooltip()
	// Tooltip should contain key sitting and working duration values.
	checks := []struct {
		substr string
		label  string
	}{
		{"Claude Gym", "app name"},
		{"30m", "sitting duration"},
		{"15m", "working duration"},
	}
	for _, c := range checks {
		if !strings.Contains(tooltip, c.substr) {
			t.Errorf("UPDATE_TOOLTIP_IDLE: tooltip missing %s: want substring %q in %q", c.label, c.substr, tooltip)
		}
	}
}

// TestTrayManager_ProfileClick_PersistsThroughReload proves that clicking a profile in
// the tray menu writes the change to disk so that a subsequent Reload() does NOT revert
// the profile back to what was previously on disk.
//
// This is the regression test for: click "Active" → cfg.Profile="active" → Reload() →
// disk said "gentle" → profile silently reverted to "gentle".
func TestTrayManager_ProfileClick_PersistsThroughReload(t *testing.T) {
	// Point Save()/LoadHealthConfig()/Reload() at a temp dir with a real file.
	dir := t.TempDir()
	setConfigDir(t, dir)

	// Load the initial config — this creates config.json on disk with profile "gentle".
	cfg, err := LoadHealthConfig()
	if err != nil {
		t.Fatalf("initial load failed: %v", err)
	}
	if cfg.Profile != "gentle" {
		t.Fatalf("precondition: initial profile on disk should be %q, got %q", "gentle", cfg.Profile)
	}

	backend := newFakeTrayBackend()

	// onReload simulates what main.go does: call cfg.Reload() to re-read from disk.
	// Before the fix, this would overwrite the in-memory profile change back to "gentle".
	reloadCalled := make(chan struct{}, 1)
	onReload := func() {
		_ = cfg.Reload() // must NOT revert cfg.Profile to "gentle"
		reloadCalled <- struct{}{}
	}

	tm := newTrayManager(backend)
	_, _ = tm.Init(cfg, onReload, nil, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// Click "Active" profile sub-item (index 2 under the Profile top-level item).
	// [0]=Show Window, [1]=Profile
	profileItem := backend.topLevelItems[1]
	if len(profileItem.subItems) < 3 {
		t.Fatalf("expected 3 profile sub-items, got %d", len(profileItem.subItems))
	}
	profileItem.subItems[2].click() // "Active"

	// Wait for onReload to complete.
	select {
	case <-reloadCalled:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("PROFILE_PERSISTS_THROUGH_RELOAD: timed out waiting for onReload to complete")
	}

	// After Save()+Reload(), the profile must still be "active" — not reverted to "gentle".
	if cfg.Profile != "active" {
		t.Errorf("PROFILE_PERSISTS_THROUGH_RELOAD: after setProfile+Reload, got %q, want %q",
			cfg.Profile, "active")
	}
}
