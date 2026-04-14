package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type MonitorRegisterRequest struct {
	ID             string         `json:"id,omitempty"`
	Project        string         `json:"project"`
	SessionKey     string         `json:"session_key"`
	Source         string         `json:"source,omitempty"`
	Title          string         `json:"title,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	EndsAt         string         `json:"ends_at,omitempty"`
	MaxTriggers    *int           `json:"max_triggers,omitempty"`
	StopOnResolved *bool          `json:"stop_on_resolved,omitempty"`
	Enabled        *bool          `json:"enabled,omitempty"`
}

func (s *APIServer) handleMonitorRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if s.monitors == nil {
		http.Error(w, "monitor store not available", http.StatusServiceUnavailable)
		return
	}

	var req MonitorRegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	project := strings.TrimSpace(req.Project)
	if project == "" {
		s.mu.RLock()
		if len(s.engines) == 1 {
			for name := range s.engines {
				project = name
			}
		}
		s.mu.RUnlock()
	}
	if project == "" {
		http.Error(w, "project is required (multiple projects configured)", http.StatusBadRequest)
		return
	}

	sessionKey := strings.TrimSpace(req.SessionKey)
	if sessionKey == "" {
		s.mu.RLock()
		engine := s.engines[project]
		s.mu.RUnlock()
		if engine != nil {
			keys := engine.ActiveSessionKeys()
			if len(keys) == 1 {
				sessionKey = keys[0]
			}
		}
	}
	if sessionKey == "" {
		http.Error(w, "session_key is required", http.StatusBadRequest)
		return
	}

	var endsAt *time.Time
	if req.EndsAt != "" {
		t, err := time.Parse(time.RFC3339, req.EndsAt)
		if err != nil {
			http.Error(w, "invalid ends_at: "+err.Error(), http.StatusBadRequest)
			return
		}
		endsAt = &t
	}
	if req.MaxTriggers != nil && *req.MaxTriggers <= 0 {
		http.Error(w, "max_triggers must be > 0", http.StatusBadRequest)
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	stopOnResolved := true
	if req.StopOnResolved != nil {
		stopOnResolved = *req.StopOnResolved
	}

	spec := &MonitorSpec{
		ID:             strings.TrimSpace(req.ID),
		Project:        project,
		SessionKey:     sessionKey,
		Source:         strings.TrimSpace(req.Source),
		Title:          strings.TrimSpace(req.Title),
		Metadata:       req.Metadata,
		Enabled:        enabled,
		EndsAt:         endsAt,
		MaxTriggers:    cloneIntPtr(req.MaxTriggers),
		StopOnResolved: stopOnResolved,
	}
	if existing := s.monitors.Get(spec.ID); existing != nil {
		spec.CreatedAt = existing.CreatedAt
		spec.TriggerCount = existing.TriggerCount
		spec.LastTriggeredAt = existing.LastTriggeredAt
	}

	out, err := s.monitors.Upsert(spec)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	apiJSON(w, http.StatusOK, out)
}

func (s *APIServer) handleMonitorList(w http.ResponseWriter, r *http.Request) {
	if s.monitors == nil {
		http.Error(w, "monitor store not available", http.StatusServiceUnavailable)
		return
	}
	project := r.URL.Query().Get("project")
	if project != "" {
		apiJSON(w, http.StatusOK, s.monitors.ListByProject(project))
		return
	}
	apiJSON(w, http.StatusOK, s.monitors.List())
}

func (s *APIServer) handleMonitorInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	if s.monitors == nil {
		http.Error(w, "monitor store not available", http.StatusServiceUnavailable)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	spec := s.monitors.Get(id)
	if spec == nil {
		http.Error(w, fmt.Sprintf("monitor %q not found", id), http.StatusNotFound)
		return
	}
	apiJSON(w, http.StatusOK, spec)
}

func (s *APIServer) handleMonitorStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if s.monitors == nil {
		http.Error(w, "monitor store not available", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		ID     string `json:"id"`
		Reason string `json:"reason,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	spec, err := s.monitors.Stop(req.ID, strings.TrimSpace(req.Reason))
	if err != nil {
		if err == ErrMonitorNotFound {
			http.Error(w, fmt.Sprintf("monitor %q not found", req.ID), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	apiJSON(w, http.StatusOK, spec)
}
