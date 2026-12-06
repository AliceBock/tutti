package agentruntime

import (
	"context"
	"strings"
	"testing"
)

func TestStandardACPPermissionModeWithAutomaticDecisionAndACPModeFallback(t *testing.T) {
	t.Parallel()

	transport := newStandardACPTransport("Antigravity ACP", "agy-session-1")
	transport.conn.configOptions = []map[string]any{
		{
			"id":           "mode",
			"name":         "Mode",
			"currentValue": "default",
			"options": []map[string]any{
				{"value": "default", "name": "Default"},
				{"value": "accept-edits", "name": "Accept edits"},
				{"value": "plan", "name": "Plan"},
			},
		},
	}
	adapterRaw, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider:                 "acp:antigravity-test",
		Name:                     "antigravity-test-acp",
		DisplayName:              "Antigravity",
		Command:                  []string{"agy", "acp"},
		PermissionConfigOptionID: "mode",
		RestrictConfigOptions:    true,
		PermissionModes: map[string]string{
			"default":      "default",
			"accept-edits": "accept-edits",
			"full-access":  "full-access",
		},
		AutomaticPermissionDecisions: map[string]string{
			"full-access": "approved",
		},
		PlanModeRuntimeID:         "plan",
		PlanModeDisabledRuntimeID: "default",
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	adapter := adapterRaw.(*standardACPAdapter)
	session := standardTestSession("acp:antigravity-test")
	session.PermissionModeID = "default"
	session.Settings = &SessionSettings{PermissionModeID: "default"}

	events, err := adapter.Start(context.Background(), session)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	session.ProviderSessionID = events[0].ProviderSessionID

	fullAccess := "full-access"
	if err := adapter.ValidateSessionSettings(session, SessionSettingsPatch{PermissionModeID: &fullAccess}); err != nil {
		t.Fatalf("ValidateSessionSettings(full-access): %v", err)
	}
	session.PermissionModeID = fullAccess
	session.Settings.PermissionModeID = fullAccess
	if err := adapter.ApplyPermissionMode(context.Background(), session); err != nil {
		t.Fatalf("ApplyPermissionMode(full-access): %v", err)
	}
	if got := adapter.automaticPermissionDecision(session.AgentSessionID); got != "approved" {
		t.Fatalf("automaticPermissionDecision(full-access) = %q, want approved", got)
	}

	acceptEdits := "accept-edits"
	if err := adapter.ValidateSessionSettings(session, SessionSettingsPatch{PermissionModeID: &acceptEdits}); err != nil {
		t.Fatalf("ValidateSessionSettings(accept-edits): %v", err)
	}
	session.PermissionModeID = acceptEdits
	session.Settings.PermissionModeID = acceptEdits
	if err := adapter.ApplyPermissionMode(context.Background(), session); err != nil {
		t.Fatalf("ApplyPermissionMode(accept-edits): %v", err)
	}
	if got := adapter.automaticPermissionDecision(session.AgentSessionID); got != "" {
		t.Fatalf("automaticPermissionDecision(accept-edits) = %q, want empty", got)
	}
	if got := asString(transport.conn.lastSetModeParams()["modeId"]); got != "accept-edits" {
		t.Fatalf("last set_mode modeId = %q, want accept-edits", got)
	}

	// Switching from accept-edits back to full-access should restore ACP mode to
	// planModeDisabledRuntimeID ("default") instead of sending unadvertised "full-access".
	session.PermissionModeID = fullAccess
	session.Settings.PermissionModeID = fullAccess
	if err := adapter.ApplyPermissionMode(context.Background(), session); err != nil {
		t.Fatalf("ApplyPermissionMode(full-access after accept-edits): %v", err)
	}
	if got := asString(transport.conn.lastSetModeParams()["modeId"]); got != "default" {
		t.Fatalf("last set_mode modeId = %q, want default", got)
	}

	undeclared := "unsupported-tier"
	if err := adapter.ValidateSessionSettings(session, SessionSettingsPatch{PermissionModeID: &undeclared}); err == nil ||
		!strings.Contains(err.Error(), `permission mode "unsupported-tier" is not advertised`) {
		t.Fatalf("ValidateSessionSettings(unsupported-tier) = %v, want not advertised error", err)
	}
}

func TestStandardACPPermissionModeWithoutACPConfigOption(t *testing.T) {
	t.Parallel()

	transport := newStandardACPTransport("DSH ACP", "dsh-session-1")
	adapterRaw, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider:              "acp:dsh-test",
		Name:                  "dsh-test-acp",
		DisplayName:           "DSH",
		Command:               []string{"dsh", "--profile", "acp"},
		RestrictConfigOptions: true,
		PermissionModes: map[string]string{
			"ask-before-write": "ask-before-write",
			"full-access":      "full-access",
		},
		AutomaticPermissionDecisions: map[string]string{
			"full-access": "approved",
		},
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	adapter := adapterRaw.(*standardACPAdapter)
	session := standardTestSession("acp:dsh-test")
	session.PermissionModeID = "ask-before-write"
	session.Settings = &SessionSettings{PermissionModeID: "ask-before-write"}

	events, err := adapter.Start(context.Background(), session)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	session.ProviderSessionID = events[0].ProviderSessionID

	fullAccess := "full-access"
	if err := adapter.ValidateSessionSettings(session, SessionSettingsPatch{PermissionModeID: &fullAccess}); err != nil {
		t.Fatalf("ValidateSessionSettings(full-access): %v", err)
	}
	session.PermissionModeID = fullAccess
	session.Settings.PermissionModeID = fullAccess
	if err := adapter.ApplyPermissionMode(context.Background(), session); err != nil {
		t.Fatalf("ApplyPermissionMode(full-access): %v", err)
	}
	if got := adapter.automaticPermissionDecision(session.AgentSessionID); got != "approved" {
		t.Fatalf("automaticPermissionDecision(full-access) = %q, want approved", got)
	}
	if got := transport.conn.lastSetModeParams(); got != nil {
		t.Fatalf("last set_mode params = %#v, want no ACP set_mode call", got)
	}
}
