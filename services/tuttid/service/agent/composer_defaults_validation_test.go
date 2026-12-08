package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	preferencesbiz "github.com/tutti-os/tutti/services/tuttid/biz/preferences"
)

func TestValidateAgentComposerDefaultsPatchUsesObservedExtensionTargetCatalog(t *testing.T) {
	ctx := context.Background()
	runtime, service := newExtensionComposerValidationService(t)
	cwdA := resolvedComposerValidationCwd(t, service, t.TempDir())
	cwdB := resolvedComposerValidationCwd(t, service, t.TempDir())
	configureCwdSensitiveExtensionModels(runtime, map[string]string{
		cwdA: "gemini-project-a",
		cwdB: "gemini-project-b",
	})

	for _, input := range []struct {
		cwd       string
		model     string
		workspace string
	}{
		{cwd: cwdA, model: "gemini-project-a", workspace: "workspace-a"},
		{cwd: cwdB, model: "gemini-project-b", workspace: "workspace-b"},
	} {
		options, err := service.GetComposerOptions(ctx, ComposerOptionsInput{
			AgentTargetID: extensionComposerValidationTargetID,
			Provider:      "acp:gemini",
			WorkspaceID:   input.workspace,
			Cwd:           input.cwd,
		})
		if err != nil {
			t.Fatalf("GetComposerOptions(%s) error = %v", input.workspace, err)
		}
		if !composerValidationConfigHasValue(options.ModelConfig, input.model) {
			t.Fatalf("model config for %s = %#v, want %q", input.workspace, options.ModelConfig, input.model)
		}
		if err := validateExtensionModelDefault(service, input.model); err != nil {
			t.Fatalf("ValidateAgentComposerDefaultsPatch(%q) error = %v", input.model, err)
		}
	}

	service.setLiveComposerModelOptionsForScope(
		newComposerLiveModelScope("acp:gemini", "workspace-other", cwdA, "extension:other-target"),
		time.Now().UTC(),
		[]ComposerConfigOptionValue{{Value: "other-target-only"}},
	)
	for _, model := range []string{"not-advertised", "other-target-only"} {
		if err := validateExtensionModelDefault(service, model); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("ValidateAgentComposerDefaultsPatch(%q) error = %v, want ErrInvalidArgument", model, err)
		}
	}
	service.InvalidateLiveComposerModels("acp:gemini")
	if err := validateExtensionModelDefault(service, "gemini-project-a"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("validation after catalog invalidation error = %v, want ErrInvalidArgument", err)
	}
}

func TestValidateAgentComposerDefaultsPatchRetainsExtensionTargetCatalogAfterDisplayTTL(t *testing.T) {
	_, service := newExtensionComposerValidationService(t)
	cachedAt := time.Unix(1_000, 0).UTC()
	scope := newComposerLiveModelScope(
		"acp:gemini",
		"workspace-stale-menu",
		t.TempDir(),
		extensionComposerValidationTargetID,
	)
	service.LiveModelCacheTTL = time.Minute
	service.setLiveComposerModelOptionsForScope(scope, cachedAt, []ComposerConfigOptionValue{
		{Value: "gemini-menu-selection", Label: "Gemini Menu Selection"},
	})

	if _, ok := service.getLiveComposerModelOptionsForScope(scope, cachedAt.Add(2*time.Minute)); ok {
		t.Fatal("display cache hit after TTL, want expired")
	}
	if err := validateExtensionModelDefault(service, "gemini-menu-selection"); err != nil {
		t.Fatalf("validation after display cache TTL error = %v", err)
	}
}

func TestServiceCreateResolvesObservedExtensionDefaultForActualCwd(t *testing.T) {
	ctx := context.Background()
	runtime, service := newExtensionComposerValidationService(t)
	cwdA := resolvedComposerValidationCwd(t, service, t.TempDir())
	cwdB := resolvedComposerValidationCwd(t, service, t.TempDir())
	configureCwdSensitiveExtensionModels(runtime, map[string]string{
		cwdA: "gemini-project-a",
		cwdB: "gemini-project-b",
	})
	if _, err := service.GetComposerOptions(ctx, ComposerOptionsInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Provider:      "acp:gemini",
		WorkspaceID:   "workspace-menu-a",
		Cwd:           cwdA,
	}); err != nil {
		t.Fatalf("GetComposerOptions() error = %v", err)
	}
	if err := validateExtensionModelDefault(service, "gemini-project-a"); err != nil {
		t.Fatalf("ValidateAgentComposerDefaultsPatch() error = %v", err)
	}
	service.AgentComposerDefaultsReader = fakeAgentComposerDefaultsReader{
		extensionComposerValidationTargetID: {Model: "gemini-project-a"},
	}
	created, err := service.Create(ctx, "workspace-create-b", CreateSessionInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Cwd:           &cwdB,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Settings == nil || created.Settings.Model != "gemini-project-b" {
		t.Fatalf("created settings = %#v, want current-cwd model", created.Settings)
	}
	if starts := visibleRuntimeStarts(runtime.startCalls); len(starts) != 1 || starts[0].Model != "gemini-project-b" {
		t.Fatalf("visible starts = %#v, want current-cwd model", starts)
	}

	explicitModel := "gemini-project-a"
	_, err = service.Create(ctx, "workspace-create-b-explicit", CreateSessionInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Cwd:           &cwdB,
		Model:         &explicitModel,
	})
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Create() explicit model error = %v, want ErrInvalidArgument", err)
	}
	if starts := visibleRuntimeStarts(runtime.startCalls); len(starts) != 1 {
		t.Fatalf("visible starts after rejected explicit model = %#v, want original start only", starts)
	}
}

func validateExtensionModelDefault(service *Service, model string) error {
	return service.ValidateAgentComposerDefaultsPatch(
		context.Background(),
		extensionComposerValidationTargetID,
		preferencesbiz.AgentComposerDefaultsPatch{
			preferencesbiz.AgentComposerDefaultsFieldModel: &model,
		},
	)
}

func TestValidateAgentComposerDefaultsPatchUsesObservedExtensionReasoningOptions(t *testing.T) {
	ctx := context.Background()
	runtime, service := newExtensionComposerValidationService(t)
	service.ExtensionComposerProfiles = extensionComposerProfileResolverStub{
		profile: ExtensionComposerProfile{
			ModelConfigOptionID:     "model",
			ReasoningConfigOptionID: "thought_level",
		},
	}
	cwd := resolvedComposerValidationCwd(t, service, t.TempDir())
	runtime.startHook = func(input RuntimeStartInput, session ProviderRuntimeSession) ProviderRuntimeSession {
		if input.Visible == nil || *input.Visible {
			return session
		}
		session.RuntimeContext = map[string]any{
			"configOptions": []any{
				map[string]any{
					"id":           "model",
					"currentValue": "gemini-4-neon",
					"options":      []any{map[string]any{"value": "gemini-4-neon", "name": "Gemini 4 Neon"}},
				},
				map[string]any{
					"id":           "reasoning_effort",
					"runtimeId":    "thought_level",
					"currentValue": "medium",
					"options": []any{
						map[string]any{"value": "low", "name": "Low"},
						map[string]any{"value": "medium", "name": "Medium"},
						map[string]any{"value": "high", "name": "High"},
					},
				},
			},
		}
		return session
	}

	options, err := service.GetComposerOptions(ctx, ComposerOptionsInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Provider:      "acp:gemini",
		WorkspaceID:   "workspace-a",
		Cwd:           cwd,
		Settings:      ComposerSettings{ReasoningEffort: "high"},
	})
	if err != nil {
		t.Fatalf("GetComposerOptions() error = %v", err)
	}
	if !options.ReasoningConfig.Configurable || options.EffectiveSettings.ReasoningEffort != "high" {
		t.Fatalf("reasoning config = %#v, effective = %#v, want requested high honored", options.ReasoningConfig, options.EffectiveSettings)
	}
	high := "high"
	if err := service.ValidateAgentComposerDefaultsPatch(ctx, extensionComposerValidationTargetID, preferencesbiz.AgentComposerDefaultsPatch{
		preferencesbiz.AgentComposerDefaultsFieldReasoningEffort: &high,
	}); err != nil {
		t.Fatalf("ValidateAgentComposerDefaultsPatch(high) error = %v", err)
	}
	ultra := "ultra"
	if err := service.ValidateAgentComposerDefaultsPatch(ctx, extensionComposerValidationTargetID, preferencesbiz.AgentComposerDefaultsPatch{
		preferencesbiz.AgentComposerDefaultsFieldReasoningEffort: &ultra,
	}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("ValidateAgentComposerDefaultsPatch(ultra) error = %v, want ErrInvalidArgument", err)
	}
}

func TestServiceCreateSkipsHiddenDiscoveryForColdDefaultExtensionLaunch(t *testing.T) {
	ctx := context.Background()
	runtime, service := newExtensionComposerValidationService(t)
	cwd := resolvedComposerValidationCwd(t, service, t.TempDir())
	hiddenStarts := 0
	runtime.startHook = func(input RuntimeStartInput, session ProviderRuntimeSession) ProviderRuntimeSession {
		if input.Visible != nil && !*input.Visible {
			hiddenStarts++
		}
		return session
	}

	if _, err := service.Create(ctx, "workspace-cold-handoff", CreateSessionInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Cwd:           &cwd,
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if hiddenStarts != 0 {
		t.Fatalf("hidden discovery starts = %d, want 0 for cold default extension launch", hiddenStarts)
	}
	if starts := visibleRuntimeStarts(runtime.startCalls); len(starts) != 1 {
		t.Fatalf("visible starts = %d, want 1", len(starts))
	}
}

func TestExtensionCreateNegotiatesExplicitSettingsOnItsOnlyProcess(t *testing.T) {
	runtime, service := newExtensionComposerValidationService(t)
	service.ExtensionComposerProfiles = extensionComposerProfileResolverStub{
		profile: ExtensionComposerProfile{
			ModelConfigOptionID: "model", ReasoningConfigOptionID: "thought_level",
			ValidateSettingsAtStartup: true,
		},
	}
	model, reasoning := "model-from-destination", "high"
	_, err := service.Create(context.Background(), "workspace-direct-start", CreateSessionInput{
		AgentTargetID: extensionComposerValidationTargetID,
		Cwd:           stringPointer(t.TempDir()), Model: &model, ReasoningEffort: &reasoning,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	starts := runtime.startCalls
	if len(starts) != 1 || starts[0].Model != model || starts[0].ReasoningEffort != reasoning {
		t.Fatalf("runtime starts = %#v, want one destination with the explicitly chosen model and reasoning", starts)
	}
}

func TestServiceCreateReservedHandoffWithRememberedModelStartsOnlyDestination(t *testing.T) {
	ctx := context.Background()
	runtime, service := newExtensionComposerValidationService(t)
	service.HandoffSessionReader = reservedComposerHandoff{sessionID: "reserved-destination"}
	service.AgentComposerDefaultsReader = fakeAgentComposerDefaultsReader{
		extensionComposerValidationTargetID: {Model: "gemini-pro"},
	}
	hiddenHook := runtime.startHook
	runtime.startHook = func(input RuntimeStartInput, session ProviderRuntimeSession) ProviderRuntimeSession {
		if input.AgentSessionID != "reserved-destination" {
			return hiddenHook(input, session)
		}
		session.RuntimeContext["configOptions"] = []any{map[string]any{
			"id": "model", "currentValue": "gemini-from-destination",
			"options": []any{map[string]any{"value": "gemini-from-destination"}},
		}}
		return session
	}
	created, err := service.Create(ctx, "workspace-handoff", CreateSessionInput{
		AgentSessionID: "reserved-destination",
		AgentTargetID:  extensionComposerValidationTargetID,
		Cwd:            stringPointer(t.TempDir()),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	// The active Chats composer can pass the workspace path, which differs
	// from the provider's session directory.
	options, err := service.GetComposerOptions(ctx, ComposerOptionsInput{
		AgentSessionID: created.ID,
		AgentTargetID:  extensionComposerValidationTargetID,
		Provider:       "acp:gemini",
		WorkspaceID:    "workspace-handoff",
		Cwd:            t.TempDir(),
	})
	if err != nil {
		t.Fatalf("GetComposerOptions() error = %v", err)
	}
	if starts := runtime.startCalls; len(starts) != 1 || starts[0].AgentSessionID != "reserved-destination" {
		t.Fatalf("provider starts = %d, want only the reserved destination", len(starts))
	}
	if options.EffectiveSettings.Model != "gemini-from-destination" {
		t.Fatalf("composer model = %q, want the destination's live model", options.EffectiveSettings.Model)
	}
}

type reservedComposerHandoff struct {
	fakeHandoffSessionReader
	sessionID string
}

func (r reservedComposerHandoff) HasAgentSessionHandoffReservation(_ context.Context, workspaceID, agentSessionID, agentTargetID string) (bool, error) {
	return workspaceID == "workspace-handoff" && agentSessionID == r.sessionID && agentTargetID == extensionComposerValidationTargetID, nil
}

func composerValidationConfigHasValue(config ComposerConfigOption, value string) bool {
	for _, option := range config.Options {
		if option.Value == value {
			return true
		}
	}
	return false
}

func resolvedComposerValidationCwd(t *testing.T, service *Service, cwd string) string {
	t.Helper()
	resolved, err := service.resolveCwd(context.Background(), &cwd)
	if err != nil {
		t.Fatalf("resolveCwd(%q) error = %v", cwd, err)
	}
	return normalizeComposerProjectScope(resolved)
}

func configureCwdSensitiveExtensionModels(runtime *fakeRuntime, modelsByCwd map[string]string) {
	runtime.startHook = func(input RuntimeStartInput, session ProviderRuntimeSession) ProviderRuntimeSession {
		if input.Visible == nil || *input.Visible {
			return session
		}
		model := modelsByCwd[input.Cwd]
		if model == "" {
			return session
		}
		session.RuntimeContext = map[string]any{
			"configOptions": []any{map[string]any{
				"id":      "model",
				"options": []any{map[string]any{"value": model, "name": model}},
			}},
		}
		return session
	}
}
