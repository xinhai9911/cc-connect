package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrMonitorNotFound           = errors.New("monitor not found")
	ErrMonitorStopped            = errors.New("monitor stopped")
	ErrMonitorExpired            = errors.New("monitor expired")
	ErrMonitorTriggerLimitReached = errors.New("monitor trigger limit reached")
)

type MonitorSpec struct {
	ID             string         `json:"id"`
	Project        string         `json:"project"`
	SessionKey     string         `json:"session_key"`
	Source         string         `json:"source,omitempty"`
	Title          string         `json:"title,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	Enabled        bool           `json:"enabled"`
	EndsAt         *time.Time     `json:"ends_at,omitempty"`
	MaxTriggers    *int           `json:"max_triggers,omitempty"`
	TriggerCount   int            `json:"trigger_count"`
	StopOnResolved bool           `json:"stop_on_resolved"`
	CreatedAt      time.Time      `json:"created_at"`
	LastTriggeredAt time.Time     `json:"last_triggered_at,omitempty"`
	StoppedAt      *time.Time     `json:"stopped_at,omitempty"`
	StopReason     string         `json:"stop_reason,omitempty"`
}

type MonitorStore struct {
	path     string
	mu       sync.Mutex
	monitors []*MonitorSpec
}

func NewMonitorStore(dataDir string) (*MonitorStore, error) {
	dir := filepath.Join(dataDir, "monitors")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &MonitorStore{path: filepath.Join(dir, "registry.json")}
	s.load()
	return s, nil
}

func GenerateMonitorID() string {
	return GenerateCronID()
}

func (s *MonitorStore) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	if err := json.Unmarshal(data, &s.monitors); err != nil {
		slog.Error("monitor: failed to load registry", "path", s.path, "error", err)
	}
}

func (s *MonitorStore) save() error {
	data, err := json.MarshalIndent(s.monitors, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWriteFile(s.path, data, 0o644)
}

func (s *MonitorStore) Upsert(spec *MonitorSpec) (*MonitorSpec, error) {
	if spec == nil {
		return nil, fmt.Errorf("monitor spec is nil")
	}
	if spec.ID == "" {
		spec.ID = GenerateMonitorID()
	}
	if spec.Project == "" {
		return nil, fmt.Errorf("project is required")
	}
	if spec.SessionKey == "" {
		return nil, fmt.Errorf("session_key is required")
	}
	if spec.CreatedAt.IsZero() {
		spec.CreatedAt = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range s.monitors {
		if m.ID == spec.ID {
			current := cloneMonitorSpec(m)
			current.Project = spec.Project
			current.SessionKey = spec.SessionKey
			current.Source = spec.Source
			current.Title = spec.Title
			current.Metadata = spec.Metadata
			current.Enabled = spec.Enabled
			current.EndsAt = cloneTimePtr(spec.EndsAt)
			current.MaxTriggers = cloneIntPtr(spec.MaxTriggers)
			current.StopOnResolved = spec.StopOnResolved
			if current.CreatedAt.IsZero() {
				current.CreatedAt = spec.CreatedAt
			}
			if current.Enabled {
				current.StoppedAt = nil
				current.StopReason = ""
			}
			s.monitors[i] = current
			if err := s.save(); err != nil {
				return nil, err
			}
			return cloneMonitorSpec(current), nil
		}
	}
	c := cloneMonitorSpec(spec)
	s.monitors = append(s.monitors, c)
	if err := s.save(); err != nil {
		return nil, err
	}
	return cloneMonitorSpec(c), nil
}

func (s *MonitorStore) List() []*MonitorSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	changed := false
	out := make([]*MonitorSpec, 0, len(s.monitors))
	for i, m := range s.monitors {
		if normalizeMonitorState(m, now) {
			changed = true
			s.monitors[i] = m
		}
		out = append(out, cloneMonitorSpec(m))
	}
	if changed {
		if err := s.save(); err != nil {
			slog.Warn("monitor: save after list normalization failed", "error", err)
		}
	}
	return out
}

func (s *MonitorStore) ListByProject(project string) []*MonitorSpec {
	all := s.List()
	var out []*MonitorSpec
	for _, m := range all {
		if m.Project == project {
			out = append(out, m)
		}
	}
	return out
}

func (s *MonitorStore) Get(id string) *MonitorSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i, m := range s.monitors {
		if m.ID != id {
			continue
		}
		if normalizeMonitorState(m, now) {
			s.monitors[i] = m
			if err := s.save(); err != nil {
				slog.Warn("monitor: save after get normalization failed", "error", err)
			}
		}
		return cloneMonitorSpec(m)
	}
	return nil
}

func (s *MonitorStore) Stop(id, reason string) (*MonitorSpec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, m := range s.monitors {
		if m.ID != id {
			continue
		}
		stopMonitor(m, time.Now(), reason)
		s.monitors[i] = m
		if err := s.save(); err != nil {
			return nil, err
		}
		return cloneMonitorSpec(m), nil
	}
	return nil, ErrMonitorNotFound
}

func (s *MonitorStore) CheckTrigger(id, project, sessionKey string) (*MonitorSpec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i, m := range s.monitors {
		if m.ID != id {
			continue
		}
		changed := normalizeMonitorState(m, now)
		if project != "" && m.Project != project {
			return nil, fmt.Errorf("monitor %q belongs to project %q, not %q", id, m.Project, project)
		}
		if sessionKey != "" && m.SessionKey != sessionKey {
			return nil, fmt.Errorf("monitor %q belongs to session %q, not %q", id, m.SessionKey, sessionKey)
		}
		switch {
		case !m.Enabled || m.StoppedAt != nil:
			if changed {
				s.monitors[i] = m
				_ = s.save()
			}
			return cloneMonitorSpec(m), ErrMonitorStopped
		case m.EndsAt != nil && now.After(*m.EndsAt):
			stopMonitor(m, now, "expired")
			s.monitors[i] = m
			_ = s.save()
			return cloneMonitorSpec(m), ErrMonitorExpired
		case m.MaxTriggers != nil && m.TriggerCount >= *m.MaxTriggers:
			stopMonitor(m, now, "max_triggers_reached")
			s.monitors[i] = m
			_ = s.save()
			return cloneMonitorSpec(m), ErrMonitorTriggerLimitReached
		default:
			if changed {
				s.monitors[i] = m
				_ = s.save()
			}
			return cloneMonitorSpec(m), nil
		}
	}
	return nil, ErrMonitorNotFound
}

func (s *MonitorStore) RecordTrigger(id string, resolved bool, endReason string) (*MonitorSpec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i, m := range s.monitors {
		if m.ID != id {
			continue
		}
		m.TriggerCount++
		m.LastTriggeredAt = now
		if resolved && m.StopOnResolved {
			reason := endReason
			if reason == "" {
				reason = "resolved"
			}
			stopMonitor(m, now, reason)
		} else if m.MaxTriggers != nil && m.TriggerCount >= *m.MaxTriggers {
			stopMonitor(m, now, "max_triggers_reached")
		}
		s.monitors[i] = m
		if err := s.save(); err != nil {
			return nil, err
		}
		return cloneMonitorSpec(m), nil
	}
	return nil, ErrMonitorNotFound
}

func normalizeMonitorState(m *MonitorSpec, now time.Time) bool {
	if m == nil {
		return false
	}
	changed := false
	if !m.Enabled && m.StoppedAt == nil {
		t := now
		m.StoppedAt = &t
		if m.StopReason == "" {
			m.StopReason = "disabled"
		}
		changed = true
	}
	if m.Enabled && m.EndsAt != nil && now.After(*m.EndsAt) {
		stopMonitor(m, now, "expired")
		changed = true
	}
	if m.Enabled && m.MaxTriggers != nil && m.TriggerCount >= *m.MaxTriggers {
		stopMonitor(m, now, "max_triggers_reached")
		changed = true
	}
	return changed
}

func stopMonitor(m *MonitorSpec, now time.Time, reason string) {
	m.Enabled = false
	t := now
	m.StoppedAt = &t
	if reason != "" {
		m.StopReason = reason
	} else if m.StopReason == "" {
		m.StopReason = "stopped"
	}
}

func cloneMonitorSpec(m *MonitorSpec) *MonitorSpec {
	if m == nil {
		return nil
	}
	c := *m
	c.EndsAt = cloneTimePtr(m.EndsAt)
	c.MaxTriggers = cloneIntPtr(m.MaxTriggers)
	c.StoppedAt = cloneTimePtr(m.StoppedAt)
	if m.Metadata != nil {
		c.Metadata = make(map[string]any, len(m.Metadata))
		for k, v := range m.Metadata {
			c.Metadata[k] = v
		}
	}
	return &c
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}
