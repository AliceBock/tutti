package agentruntime

import (
	"context"
	"strings"
	"testing"
)

func TestOpenStandardACPAdapterCacheFailsClosedAcrossTargetBindings(t *testing.T) {
	adapter, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider:       "acp:example",
		Name:           "example-acp",
		Command:        []string{"example", "--acp"},
		AgentTargetID:  "extension:example-a",
		InstallationID: "example@1.0.0",
	}, nil, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	controller := NewController([]Adapter{adapter}, nil)
	exact := AdapterResolveInput{
		Provider:      "acp:example",
		AgentTargetID: "extension:example-a",
		ProviderTargetRef: map[string]any{
			"kind":                    "agent_extension",
			"extensionInstallationId": "example@1.0.0",
		},
	}
	resolved, err := controller.resolveAdapter(context.Background(), exact)
	if err != nil || resolved != adapter {
		t.Fatalf("exact binding resolved adapter = %#v, error = %v", resolved, err)
	}

	tests := []struct {
		name  string
		input AdapterResolveInput
	}{
		{
			name: "target",
			input: AdapterResolveInput{
				Provider:      exact.Provider,
				AgentTargetID: "extension:example-b",
				ProviderTargetRef: map[string]any{
					"kind":                    "agent_extension",
					"extensionInstallationId": "example@1.0.0",
				},
			},
		},
		{
			name: "installation",
			input: AdapterResolveInput{
				Provider:      exact.Provider,
				AgentTargetID: exact.AgentTargetID,
				ProviderTargetRef: map[string]any{
					"kind":                    "agent_extension",
					"extensionInstallationId": "example@2.0.0",
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := controller.resolveAdapter(context.Background(), tt.input); err == nil ||
				!strings.Contains(err.Error(), "cached adapter binding mismatch") {
				t.Fatalf("resolveAdapter error = %v, want binding mismatch", err)
			}
		})
	}
}

func TestStandardACPUsesSignedConfigOptionIDsForReadAndWrite(t *testing.T) {
	for _, settings := range []struct {
		name, model, reasoning, wantModel, wantReasoning string
		preferred                                        bool
		wantCalls                                        int
		wantError                                        string
	}{
		{"explicit", "example-pro", "deep", "example-pro", "deep", false, 2, ""},
		{"remembered", "example-pro", "deep", "example-pro", "deep", true, 2, ""},
		{"retired preferences", "retired", "retired", "example-basic", "medium", true, 0, ""},
		{"unadvertised model", "retired", "deep", "", "", false, 0, "model"},
		{"unadvertised effort", "example-pro", "retired", "", "", false, 1, "reasoning effort"},
	} {
		t.Run(settings.name, func(t *testing.T) {
			testStandardACPConfigOptions(t, settings.preferred, settings.model, settings.reasoning, settings.wantModel, settings.wantReasoning, settings.wantCalls, settings.wantError)
		})
	}
}

func testStandardACPConfigOptions(t *testing.T, preferred bool, model, reasoning, wantModel, wantReasoning string, wantCalls int, wantError string) {
	t.Helper()
	transport := newStandardACPTransport("Example Agent", "example-session-1")
	transport.conn.configOptions = []map[string]any{
		{
			"id":           "model-choice",
			"currentValue": "example-basic",
			"options": []any{
				map[string]any{"name": "Basic", "value": "example-basic"},
				map[string]any{"name": "Pro", "value": "example-pro"},
			},
		},
		{
			"id":           "thought-level",
			"currentValue": "medium",
			"options": []any{
				map[string]any{"name": "Medium", "value": "medium"},
				map[string]any{"name": "Deep", "value": "deep"},
			},
		},
	}
	adapterRaw, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider:                "acp:example",
		Name:                    "example-acp",
		Command:                 []string{"example", "--acp"},
		ModelConfigOptionID:     "model-choice",
		ReasoningConfigOptionID: "thought-level",
		RestrictConfigOptions:   true,
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	adapter := adapterRaw.(*standardACPAdapter)
	session := standardTestSession("acp:example")
	ctx := context.Background()
	if preferred {
		ctx = WithACPStartupPreferences(ctx, session.AgentSessionID, model, reasoning)
	} else {
		session.Settings = &SessionSettings{Model: model, ReasoningEffort: reasoning}
		ctx = WithACPStartupSettingsValidation(ctx, session.AgentSessionID)
	}
	_, startErr := adapter.Start(ctx, session)
	calls := transport.conn.setConfigOptionCalls()
	if wantError != "" {
		if startErr == nil || !strings.Contains(startErr.Error(), wantError) || len(calls) != wantCalls {
			t.Fatalf("Start error = %v, config option calls = %#v, want %q with %d writes", startErr, calls, wantError, wantCalls)
		}
		return
	}
	if startErr != nil {
		t.Fatalf("Start: %v", startErr)
	}
	if len(calls) != wantCalls {
		t.Fatalf("config option calls = %#v, want %d", calls, wantCalls)
	}
	if wantCalls == 2 && (asString(calls[0]["configId"]) != "model-choice" || asString(calls[1]["configId"]) != "thought-level") {
		t.Fatalf("config option calls = %#v, want signed model/reasoning ids", calls)
	}
	snapshot := adapter.SessionState(session)
	if snapshot.Settings == nil || snapshot.Settings.Model != wantModel || snapshot.Settings.ReasoningEffort != wantReasoning {
		t.Fatalf("session settings = %#v, want model %q and reasoning %q", snapshot.Settings, wantModel, wantReasoning)
	}
}

func TestOpenStandardACPReasoningAliasesRoundTripCanonicalProjectionAndRuntimeWrite(t *testing.T) {
	for _, runtimeID := range []string{"reasoning_effort", "model_reasoning_effort", "effort", "thought_level"} {
		runtimeID := runtimeID
		t.Run(runtimeID, func(t *testing.T) {
			transport := newStandardACPTransport("Example Agent", "example-session-1")
			transport.conn.configOptions = []map[string]any{{
				"id":           runtimeID,
				"currentValue": "medium",
				"options": []any{
					map[string]any{"name": "Medium", "value": "medium"},
					map[string]any{"name": "High", "value": "high"},
				},
			}}
			adapterRaw, err := NewStandardACPAdapter(StandardACPAdapterConfig{
				Provider: "acp:example",
				Name:     "example-acp",
				Command:  []string{"example", "--acp"},
			}, transport, LegacyHostMetadata())
			if err != nil {
				t.Fatalf("NewStandardACPAdapter: %v", err)
			}
			adapter := adapterRaw.(*standardACPAdapter)
			session := standardTestSession("acp:example")
			session.Settings = &SessionSettings{ReasoningEffort: "high"}
			if _, err := adapter.Start(context.Background(), session); err != nil {
				t.Fatalf("Start: %v", err)
			}
			calls := transport.conn.setConfigOptionCalls()
			if len(calls) != 1 || asString(calls[0]["configId"]) != runtimeID {
				t.Fatalf("config calls = %#v, want runtime id %q", calls, runtimeID)
			}
			state := adapter.SessionState(session)
			descriptors, _ := state.RuntimeContext["configOptions"].([]map[string]any)
			projected := configOptionByID(descriptors, "reasoning_effort")
			if projected == nil {
				t.Fatalf("configOptions = %#v, want canonical reasoning_effort", descriptors)
			}
			if runtimeID != "reasoning_effort" && asString(projected["runtimeId"]) != runtimeID {
				t.Fatalf("projected runtimeId = %#v, want %q", projected["runtimeId"], runtimeID)
			}
		})
	}
}

func TestCanonicalACPReasoningAliasPrecedenceIsDeterministicAndPreservesUnknownOptions(t *testing.T) {
	orders := [][]map[string]any{
		{{"id": "thought_level", "currentValue": "deep"}, {"id": "effort", "currentValue": "high"}, {"id": "sandbox", "currentValue": "strict"}},
		{{"id": "sandbox", "currentValue": "strict"}, {"id": "effort", "currentValue": "high"}, {"id": "thought_level", "currentValue": "deep"}},
	}
	for _, descriptors := range orders {
		projected := canonicalACPConfigOptionDescriptorsForRuntimeContext(descriptors)
		reasoning := configOptionByID(projected, "reasoning_effort")
		if reasoning == nil || asString(reasoning["runtimeId"]) != "effort" || asString(reasoning["currentValue"]) != "high" {
			t.Fatalf("projected descriptors = %#v, want effort alias precedence", projected)
		}
		if configOptionByID(projected, "sandbox") == nil {
			t.Fatalf("projected descriptors = %#v, want unknown sandbox option preserved", projected)
		}
	}
}

func TestOpenStandardACPSettingsValidationRejectsUnadvertisedValuesBeforeWrites(t *testing.T) {
	transport := newStandardACPTransport("Example Agent", "example-session-1")
	transport.conn.configOptions = []map[string]any{
		{
			"id":           "model",
			"currentValue": "example-pro",
			"options": []any{
				map[string]any{"name": "Example Pro", "value": "example-pro"},
				map[string]any{"name": "Example Fast", "value": "example-fast"},
			},
		},
		{
			"id":           "mode",
			"currentValue": "default",
			"options": []any{
				map[string]any{"name": "Default", "value": "default"},
				map[string]any{"name": "Automatic", "value": "auto"},
			},
		},
		{
			"id":           "effort",
			"currentValue": "medium",
			"options": []any{
				map[string]any{"name": "Medium", "value": "medium"},
				map[string]any{"name": "High", "value": "high"},
			},
		},
	}
	adapter, err := NewStandardACPAdapter(StandardACPAdapterConfig{
		Provider: "acp:example",
		Name:     "example-acp",
		Command:  []string{"example", "--acp"},
		PermissionModes: map[string]string{
			"ask-before-write": "default",
			"auto":             "auto",
		},
	}, transport, LegacyHostMetadata())
	if err != nil {
		t.Fatalf("NewStandardACPAdapter: %v", err)
	}
	controller := NewController([]Adapter{adapter}, nil)
	started, err := controller.Start(context.Background(), StartInput{
		RoomID:           "room-1",
		AgentSessionID:   "session-1",
		Provider:         "acp:example",
		CWD:              "/workspace",
		PermissionModeID: "ask-before-write",
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	invalidMode := "full-access"
	if _, err := controller.UpdateSettings(context.Background(), UpdateSettingsInput{
		RoomID: started.Session.RoomID, AgentSessionID: started.Session.AgentSessionID,
		Settings: SessionSettingsPatch{PermissionModeID: &invalidMode},
	}); err == nil {
		t.Fatal("UpdateSettings invalid permission mode error = nil")
	}
	invalidReasoning := "extreme"
	if _, err := controller.UpdateSettings(context.Background(), UpdateSettingsInput{
		RoomID: started.Session.RoomID, AgentSessionID: started.Session.AgentSessionID,
		Settings: SessionSettingsPatch{ReasoningEffort: &invalidReasoning},
	}); err == nil {
		t.Fatal("UpdateSettings invalid reasoning value error = nil")
	}
	invalidModel := "unadvertised-model"
	if _, err := controller.UpdateSettings(context.Background(), UpdateSettingsInput{
		RoomID: started.Session.RoomID, AgentSessionID: started.Session.AgentSessionID,
		Settings: SessionSettingsPatch{Model: &invalidModel},
	}); err == nil {
		t.Fatal("UpdateSettings invalid model error = nil")
	}
	validModel := "example-fast"
	if _, err := controller.UpdateSettings(context.Background(), UpdateSettingsInput{
		RoomID: started.Session.RoomID, AgentSessionID: started.Session.AgentSessionID,
		Settings: SessionSettingsPatch{Model: &validModel},
	}); err != nil {
		t.Fatalf("UpdateSettings advertised model error = %v", err)
	}
	validReasoning := "high"
	if _, err := controller.UpdateSettings(context.Background(), UpdateSettingsInput{
		RoomID: started.Session.RoomID, AgentSessionID: started.Session.AgentSessionID,
		Settings: SessionSettingsPatch{ReasoningEffort: &validReasoning},
	}); err != nil {
		t.Fatalf("UpdateSettings advertised reasoning error = %v", err)
	}
	stored, ok := controller.Session(started.Session.RoomID, started.Session.AgentSessionID)
	if !ok || stored.PermissionModeID != "ask-before-write" {
		t.Fatalf("stored session = %#v, want original permission mode", stored)
	}
}

func TestApplyACPModesResultProjectsRuntimeModeCatalog(t *testing.T) {
	state := newACPLiveState()
	applyACPModesResult(&state, []byte(`{
		"modes": {
			"currentModeId": "default",
			"availableModes": [
				{"id":"default","name":"Default","description":"Ask first"},
				{"id":"auto","name":"Automatic"}
			]
		}
	}`))
	if state.currentMode != "default" || !acpConfigOptionAdvertisesValue(state, "mode", "auto") {
		t.Fatalf("mode live state = %#v, want advertised runtime modes", state)
	}
}
