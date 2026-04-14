package main

import "testing"

func TestParseInjectArgs_UsesEnvFallback(t *testing.T) {
	t.Setenv("CC_PROJECT", "kernel")
	t.Setenv("CC_SESSION_KEY", "lark:chat-1:user-1")

	req, dataDir, err := parseInjectArgs([]string{"--source", "monitor", "--message", "check RIVER now"})
	if err != nil {
		t.Fatalf("parseInjectArgs returned error: %v", err)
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
	if req.Source != "monitor" {
		t.Fatalf("source = %q, want monitor", req.Source)
	}
}

func TestParseInjectArgs_RequiresSessionKey(t *testing.T) {
	_, _, err := parseInjectArgs([]string{"--message", "hello"})
	if err == nil {
		t.Fatal("expected error when session key is missing")
	}
}

func TestParseInjectArgs_DefaultsSource(t *testing.T) {
	t.Setenv("CC_SESSION_KEY", "lark:chat-1:user-1")
	req, _, err := parseInjectArgs([]string{"--message", "hello"})
	if err != nil {
		t.Fatalf("parseInjectArgs returned error: %v", err)
	}
	if req.Source != "inject" {
		t.Fatalf("source = %q, want inject", req.Source)
	}
}
