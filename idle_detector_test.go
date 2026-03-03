package main

import (
	"testing"
)

func TestIdleDetector_Stub(t *testing.T) {
	stub := &stubIdleDetector{}

	dur, ok := stub.IdleDuration()
	if ok {
		t.Error("STUB_NEVER_CRASHES: stub IdleDuration should return false for ok")
	}
	if dur != 0 {
		t.Errorf("STUB_NEVER_CRASHES: stub IdleDuration should return 0, got %v", dur)
	}
	if stub.Available() {
		t.Error("STUB_NEVER_CRASHES: stub Available should return false")
	}
}

func TestIdleDetector_New(t *testing.T) {
	detector := NewIdleDetector()
	if detector == nil {
		t.Fatal("CONSTRUCTOR_RETURNS_NON_NIL: NewIdleDetector() returned nil")
	}
}
