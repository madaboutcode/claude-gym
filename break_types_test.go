package main

import (
	"testing"
)

func TestBreakType_Constants(t *testing.T) {
	constants := []struct {
		name  string
		value BreakType
	}{
		{"BreakNone", BreakNone},
		{"BreakMicrobreak", BreakMicrobreak},
		{"BreakFull", BreakFull},
		{"BreakStandUp", BreakStandUp},
	}

	seen := make(map[BreakType]string)
	for _, c := range constants {
		if prev, exists := seen[c.value]; exists {
			t.Errorf("BreakType constant %s has the same value as %s (%d)", c.name, prev, c.value)
		}
		seen[c.value] = c.name
	}
}

func TestActivitySnapshot_ZeroValue(t *testing.T) {
	var snap ActivitySnapshot

	if snap.BreakInProgress != false {
		t.Errorf("expected BreakInProgress==false, got %v", snap.BreakInProgress)
	}
	if snap.AllSessionsBusy != false {
		t.Errorf("expected AllSessionsBusy==false, got %v", snap.AllSessionsBusy)
	}
	if snap.LastBreakType != BreakNone {
		t.Errorf("expected LastBreakType==BreakNone (0), got %v", snap.LastBreakType)
	}
	if snap.SittingDuration != 0 {
		t.Errorf("expected SittingDuration==0, got %v", snap.SittingDuration)
	}
	if snap.WorkingDuration != 0 {
		t.Errorf("expected WorkingDuration==0, got %v", snap.WorkingDuration)
	}
}
