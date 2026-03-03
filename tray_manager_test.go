package main

import (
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

// TestTrayManager_Init verifies that Init() returns non-nil start and end functions.
// Guarantee: INIT_RETURNS_FUNCTIONS
func TestTrayManager_Init(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()
	tm := newTrayManager(cfg, nil, nil, backend)

	start, end := tm.Init(cfg, nil, nil)

	if start == nil {
		t.Error("INIT_RETURNS_FUNCTIONS: Init() returned nil start function")
	}
	if end == nil {
		t.Error("INIT_RETURNS_FUNCTIONS: Init() returned nil end function")
	}
}

// TestTrayManager_ReloadCallback verifies that clicking "Reload Config" invokes
// the onReload callback exactly once.
// Guarantee: RELOAD_CALLBACK
func TestTrayManager_ReloadCallback(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()

	var reloadCount atomic.Int32
	onReload := func() { reloadCount.Add(1) }

	tm := newTrayManager(cfg, onReload, nil, backend)
	_, _ = tm.Init(cfg, onReload, nil)

	// Trigger the onReady callback — this populates mReload and starts listenMenuClicks.
	backend.simulateReady()

	// Give listenMenuClicks goroutine time to start.
	time.Sleep(10 * time.Millisecond)

	// Simulate user clicking "Reload Config".
	// mReload is the 2nd top-level item (index 1): [0]=Profile, [1]=Reload Config, [2]=Quit
	// (separators don't create items in our fake)
	if len(backend.topLevelItems) < 2 {
		t.Fatalf("RELOAD_CALLBACK: expected at least 2 top-level menu items, got %d", len(backend.topLevelItems))
	}
	reloadItem := backend.topLevelItems[1]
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

	tm := newTrayManager(cfg, nil, onQuit, backend)
	_, _ = tm.Init(cfg, nil, onQuit)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// Quit is the 3rd top-level item (index 2): [0]=Profile, [1]=Reload Config, [2]=Quit
	if len(backend.topLevelItems) < 3 {
		t.Fatalf("QUIT_CALLBACK: expected at least 3 top-level menu items, got %d", len(backend.topLevelItems))
	}
	quitItem := backend.topLevelItems[2]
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
	tm := newTrayManager(cfg, nil, nil, backend)
	_, _ = tm.Init(cfg, nil, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// Profile item is index 0; it has 3 sub-items: Gentle, Moderate, Active
	profileItem := backend.topLevelItems[0]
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

	tm := newTrayManager(cfg, onReload, nil, backend)
	_, _ = tm.Init(cfg, onReload, nil)

	backend.simulateReady()
	time.Sleep(10 * time.Millisecond)

	// Click "Active" profile sub-item (index 2 under profile item)
	profileItem := backend.topLevelItems[0]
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
	tm := newTrayManager(cfg, nil, nil, backend)

	snapshot := ActivitySnapshot{
		AllSessionsBusy: true,
		BusyDuration:    45 * time.Second,
	}

	tm.UpdateTooltip(snapshot, nil)

	tooltip := backend.lastTooltip()
	if tooltip == "" {
		t.Fatal("UPDATE_TOOLTIP_BUSY: expected non-empty tooltip")
	}
	// Tooltip should mention "45s" of busy time
	expected := "Claude Gym — Claude is working (45s), you're free!"
	if tooltip != expected {
		t.Errorf("UPDATE_TOOLTIP_BUSY: got %q, want %q", tooltip, expected)
	}
}

// TestTrayManager_UpdateTooltip_IdleState verifies tooltip text when user is at desk but sessions are idle.
func TestTrayManager_UpdateTooltip_IdleState(t *testing.T) {
	cfg := &HealthConfig{Profile: "gentle"}
	backend := newFakeTrayBackend()
	tm := newTrayManager(cfg, nil, nil, backend)

	snapshot := ActivitySnapshot{
		AllSessionsBusy: false,
		SittingDuration: 30 * time.Minute,
		WorkingDuration: 15 * time.Minute,
	}

	tm.UpdateTooltip(snapshot, nil)

	tooltip := backend.lastTooltip()
	expected := "Claude Gym — sitting 30m, working 15m"
	if tooltip != expected {
		t.Errorf("UPDATE_TOOLTIP_IDLE: got %q, want %q", tooltip, expected)
	}
}
