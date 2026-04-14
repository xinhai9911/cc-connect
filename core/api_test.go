package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleSend_AllowsAttachmentOnly(t *testing.T) {
	engine := NewEngine("test", &stubAgent{}, []Platform{&stubMediaPlatform{stubPlatformEngine: stubPlatformEngine{n: "test"}}}, "", LangEnglish)
	engine.interactiveStates["session-1"] = &interactiveState{
		platform: &stubMediaPlatform{stubPlatformEngine: stubPlatformEngine{n: "test"}},
		replyCtx: "reply-ctx",
	}

	api := &APIServer{engines: map[string]*Engine{"test": engine}}
	reqBody := SendRequest{
		Project:    "test",
		SessionKey: "session-1",
		Images: []ImageAttachment{{
			MimeType: "image/png",
			Data:     []byte("img"),
			FileName: "chart.png",
		}},
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/send", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	api.handleSend(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleInject_UsesSyntheticIdentityDefaults(t *testing.T) {
	platform := &stubProactiveSendPlatform{
		stubMediaPlatform: stubMediaPlatform{stubPlatformEngine: stubPlatformEngine{n: "lark"}},
	}
	agentSession := newResultAgentSession("handled")
	agent := &resultAgent{session: agentSession}
	engine := NewEngine("test", agent, []Platform{platform}, "", LangEnglish)
	api := &APIServer{engines: map[string]*Engine{"test": engine}}

	reqBody := InjectRequest{
		Project:    "test",
		SessionKey: "lark:chat-1:user-1",
		Message:    "Analyze this monitor event.",
		Source:     "monitor",
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/inject", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	api.handleInject(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if len(agentSession.sentPrompts) != 1 || agentSession.sentPrompts[0] == "" {
		t.Fatalf("agent prompts = %#v, want injected prompt", agentSession.sentPrompts)
	}
}

func TestHandleMonitorTrigger_BuildsStructuredMonitorMessage(t *testing.T) {
	platform := &stubProactiveSendPlatform{
		stubMediaPlatform: stubMediaPlatform{stubPlatformEngine: stubPlatformEngine{n: "lark"}},
	}
	agentSession := newResultAgentSession("handled")
	agent := &resultAgent{session: agentSession}
	engine := NewEngine("test", agent, []Platform{platform}, "", LangEnglish)
	api := &APIServer{engines: map[string]*Engine{"test": engine}}

	reqBody := MonitorTriggerRequest{
		Project:    "test",
		SessionKey: "lark:chat-1:user-1",
		Source:     "river",
		Title:      "RIVER OI spike",
		Summary:    "OI moved quickly",
		Details:    "5m OI +25%",
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/monitor/trigger", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	api.handleMonitorTrigger(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if len(agentSession.sentPrompts) != 1 || !bytes.Contains([]byte(agentSession.sentPrompts[0]), []byte("RIVER OI spike")) {
		t.Fatalf("agent prompts = %#v, want structured monitor prompt", agentSession.sentPrompts)
	}
}
