package core

import (
	"errors"
	"testing"
	"time"
)

func TestMonitorStore_StopAtMaxTriggers(t *testing.T) {
	store, err := NewMonitorStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewMonitorStore: %v", err)
	}
	max := 2
	spec, err := store.Upsert(&MonitorSpec{
		ID:             "river",
		Project:        "kernel",
		SessionKey:     "lark:chat:user",
		Enabled:        true,
		MaxTriggers:    &max,
		StopOnResolved: true,
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if _, err := store.CheckTrigger(spec.ID, spec.Project, spec.SessionKey); err != nil {
		t.Fatalf("CheckTrigger before first run: %v", err)
	}
	if _, err := store.RecordTrigger(spec.ID, false, ""); err != nil {
		t.Fatalf("RecordTrigger #1: %v", err)
	}
	if _, err := store.CheckTrigger(spec.ID, spec.Project, spec.SessionKey); err != nil {
		t.Fatalf("CheckTrigger before second run: %v", err)
	}
	got, err := store.RecordTrigger(spec.ID, false, "")
	if err != nil {
		t.Fatalf("RecordTrigger #2: %v", err)
	}
	if got.Enabled {
		t.Fatalf("enabled = true, want false after max triggers")
	}
	if got.StopReason != "max_triggers_reached" {
		t.Fatalf("stop reason = %q, want max_triggers_reached", got.StopReason)
	}
	if _, err := store.CheckTrigger(spec.ID, spec.Project, spec.SessionKey); !errors.Is(err, ErrMonitorStopped) && !errors.Is(err, ErrMonitorTriggerLimitReached) {
		t.Fatalf("CheckTrigger after limit err = %v, want stopped/limit", err)
	}
}

func TestMonitorStore_StopOnResolved(t *testing.T) {
	store, err := NewMonitorStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewMonitorStore: %v", err)
	}
	spec, err := store.Upsert(&MonitorSpec{
		ID:             "ci",
		Project:        "kernel",
		SessionKey:     "lark:chat:user",
		Enabled:        true,
		StopOnResolved: true,
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	got, err := store.RecordTrigger(spec.ID, true, "build_green")
	if err != nil {
		t.Fatalf("RecordTrigger: %v", err)
	}
	if got.Enabled {
		t.Fatalf("enabled = true, want false after resolved")
	}
	if got.StopReason != "build_green" {
		t.Fatalf("stop reason = %q, want build_green", got.StopReason)
	}
}

func TestMonitorStore_Expires(t *testing.T) {
	store, err := NewMonitorStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewMonitorStore: %v", err)
	}
	expired := time.Now().Add(-time.Minute)
	spec, err := store.Upsert(&MonitorSpec{
		ID:             "expiry",
		Project:        "kernel",
		SessionKey:     "lark:chat:user",
		Enabled:        true,
		EndsAt:         &expired,
		StopOnResolved: true,
	})
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	got, err := store.CheckTrigger(spec.ID, spec.Project, spec.SessionKey)
	if !errors.Is(err, ErrMonitorExpired) && !errors.Is(err, ErrMonitorStopped) {
		t.Fatalf("CheckTrigger err = %v, want expired/stopped", err)
	}
	if got == nil || got.Enabled {
		t.Fatalf("monitor not disabled after expiry: %#v", got)
	}
}
