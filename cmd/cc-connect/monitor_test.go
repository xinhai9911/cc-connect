package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMonitorTriggerArgs_UsesEnvFallback(t *testing.T) {
	t.Setenv("CC_PROJECT", "kernel")
	t.Setenv("CC_SESSION_KEY", "lark:chat-1:user-1")

	req, dataDir, err := parseMonitorTriggerArgs([]string{
		"--source", "river",
		"--title", "RIVER OI spike",
		"--summary", "OI moved quickly",
	})
	if err != nil {
		t.Fatalf("parseMonitorTriggerArgs returned error: %v", err)
	}
	if dataDir != "" {
		t.Fatalf("dataDir = %q, want empty", dataDir)
	}
	if req.Project != "kernel" {
		t.Fatalf("project = %q, want kernel", req.Project)
	}
	if req.SessionKey != "lark:chat-1:user-1" {
		t.Fatalf("session = %q, want lark:chat-1:user-1", req.SessionKey)
	}
}

func TestParseMonitorTriggerArgs_JSONFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "event.json")
	payload := `{
  "project": "kernel",
  "session_key": "lark:chat-1:user-1",
  "source": "ci",
  "title": "CI failed",
  "summary": "main branch failed"
}`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatalf("write json: %v", err)
	}

	req, _, err := parseMonitorTriggerArgs([]string{"--json-file", path})
	if err != nil {
		t.Fatalf("parseMonitorTriggerArgs returned error: %v", err)
	}
	if req.Title != "CI failed" {
		t.Fatalf("title = %q, want CI failed", req.Title)
	}
}

func TestParseMonitorTriggerArgs_PositionalMessage(t *testing.T) {
	t.Setenv("CC_PROJECT", "kernel")
	t.Setenv("CC_SESSION_KEY", "lark:chat-1:user-1")
	req, _, err := parseMonitorTriggerArgs([]string{"raw", "monitor", "message"})
	if err != nil {
		t.Fatalf("parseMonitorTriggerArgs returned error: %v", err)
	}
	if !strings.Contains(req.Message, "raw monitor message") {
		t.Fatalf("message = %q, want positional message", req.Message)
	}
}
