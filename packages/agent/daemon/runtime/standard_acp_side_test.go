package agentruntime

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStandardACPSideCapabilities(t *testing.T) {
	t.Parallel()

	transport := newStandardACPTransport("DSH ACP", "dsh-session-1")
	adapter, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider: "acp:dsh", Name: "dsh-acp", DisplayName: "DSH ACP", Command: []string{"dsh", "--profile", "acp"},
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	sideAdapter, ok := adapter.(SideConversationAdapter)
	if !ok {
		t.Fatal("standardACPAdapter does not implement SideConversationAdapter")
	}
	caps, err := sideAdapter.SideCapabilities(t.Context(), standardTestSession("acp:dsh"))
	if err != nil {
		t.Fatalf("SideCapabilities(root): %v", err)
	}
	if !validRequiredSideCapabilities(caps) {
		t.Fatalf("SideCapabilities(root) = %+v, want all required flags true", caps)
	}
	sideSession := standardTestSession("acp:dsh")
	sideSession.Scope = RuntimeSessionScopeSide
	sideCaps, err := sideAdapter.SideCapabilities(t.Context(), sideSession)
	if err != nil {
		t.Fatalf("SideCapabilities(side): %v", err)
	}
	if sideCaps.Supported {
		t.Fatalf("SideCapabilities(side) = %+v, want Supported=false", sideCaps)
	}
}

func TestStandardACPOpenSideInjectsReferenceContextAndIsolatesParent(t *testing.T) {
	t.Parallel()

	transport := &multiProcStandardACPTransport{
		agentTitle: "DSH ACP",
		sessionID:  "dsh-provider-session",
	}
	adapter, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider: "acp:dsh", Name: "dsh-acp", DisplayName: "DSH ACP", Command: []string{"dsh", "--profile", "acp"},
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}

	controller := NewController([]Adapter{adapter}, nil)

	parent := standardTestSession("acp:dsh")
	parent.AgentSessionID = "parent-session"
	parent.RootAgentSessionID = "parent-session"
	if _, err := controller.Start(t.Context(), StartInput{
		RoomID:         parent.RoomID,
		AgentSessionID: parent.AgentSessionID,
		Provider:       parent.Provider,
		CWD:            parent.CWD,
	}); err != nil {
		t.Fatalf("controller.Start(parent): %v", err)
	}

	openCtx := WithSideConversationReferenceContext(
		t.Context(),
		"User: How does handoff work?\nAssistant: Handoff pairs sessions across agents.",
	)
	opened, err := controller.OpenSide(openCtx, SideConversationOpenInput{
		RoomID:               parent.RoomID,
		SourceAgentSessionID: parent.AgentSessionID,
		SideAgentSessionID:   "side-session",
		RequestID:            "req-side-1",
	})
	if err != nil {
		t.Fatalf("controller.OpenSide: %v", err)
	}
	if opened.Session.Scope != RuntimeSessionScopeSide || opened.Session.AgentSessionID != "side-session" {
		t.Fatalf("opened side session = %+v", opened.Session)
	}
	if !validRequiredSideCapabilities(opened.Capabilities) {
		t.Fatalf("opened side capabilities = %+v", opened.Capabilities)
	}

	waitForIdle := func(sessionID string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if !controller.HasActiveTurn(parent.RoomID, sessionID) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		s, _ := controller.get(parent.RoomID, sessionID)
		t.Fatalf("timed out waiting for %s turn to finish (status=%q active=%v)",
			sessionID, s.Status, controller.HasActiveTurn(parent.RoomID, sessionID))
	}

	// Send first prompt in Side: must include parent reference context & boundary.
	if _, err := controller.Exec(t.Context(), ExecInput{
		RoomID:         parent.RoomID,
		AgentSessionID: "side-session",
		TurnID:         "turn-side-1",
		Content:        []PromptContentBlock{{Type: "text", Text: "Explain pairing briefly"}},
	}); err != nil {
		t.Fatalf("controller.Exec(side turn 1): %v", err)
	}
	waitForIdle("side-session")
	if len(transport.conns) < 2 {
		t.Fatalf("transport connections = %d, want >= 2 (parent + side)", len(transport.conns))
	}
	sideConn := transport.conns[1]
	firstPromptText := acpPromptParamsJoinedText(sideConn.lastPromptParams())
	if !strings.Contains(firstPromptText, "<parent_conversation_context>") ||
		!strings.Contains(firstPromptText, "How does handoff work?") ||
		!strings.Contains(firstPromptText, "<side_conversation_boundary>") {
		t.Fatalf("first side prompt missing injected context/boundary: %q", firstPromptText)
	}

	// Second prompt in Side must NOT re-inject initial context.
	if _, err := controller.Exec(t.Context(), ExecInput{
		RoomID:         parent.RoomID,
		AgentSessionID: "side-session",
		TurnID:         "turn-side-2",
		Content:        []PromptContentBlock{{Type: "text", Text: "Follow-up question"}},
	}); err != nil {
		t.Fatalf("controller.Exec(side turn 2): %v", err)
	}
	waitForIdle("side-session")
	secondPromptText := acpPromptParamsJoinedText(sideConn.lastPromptParams())
	if strings.Contains(secondPromptText, "<side_conversation_boundary>") {
		t.Fatalf("second side prompt unexpectedly re-injected boundary: %q", secondPromptText)
	}

	// Closing Side must leave parent session intact.
	if _, err := controller.Close(context.Background(), CloseInput{
		RoomID:         parent.RoomID,
		AgentSessionID: "side-session",
	}); err != nil {
		t.Fatalf("controller.Close(side): %v", err)
	}
	if _, ok := controller.get(parent.RoomID, parent.AgentSessionID); !ok {
		t.Fatal("parent session disappeared after closing side session")
	}
}

func acpPromptParamsJoinedText(params map[string]any) string {
	rawBlocks, _ := params["prompt"].([]any)
	var parts []string
	for _, block := range rawBlocks {
		if m, ok := block.(map[string]any); ok {
			if text, _ := m["text"].(string); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "\n")
}
