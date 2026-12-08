package agent

import (
	"context"
	"fmt"
	"strings"

	preferencesbiz "github.com/tutti-os/tutti/services/tuttid/biz/preferences"
)

func (s *Service) ValidateAgentComposerDefaultsPatch(
	ctx context.Context,
	agentTargetID string,
	patch preferencesbiz.AgentComposerDefaultsPatch,
) error {
	launchInput := CreateSessionInput{
		AgentTargetID: agentTargetID,
	}
	launch, err := s.resolveCreateSessionLaunch(ctx, "", &launchInput)
	if err != nil {
		return err
	}
	settings := ComposerSettings{}
	for field, value := range patch {
		if value == nil || field == preferencesbiz.AgentComposerDefaultsFieldCodexSaverMode || field == preferencesbiz.AgentComposerDefaultsFieldRTKSaverMode {
			continue
		}
		selected := agentComposerDefaultsPatchText(value)
		switch field {
		case preferencesbiz.AgentComposerDefaultsFieldModel:
			settings.Model = selected
		case preferencesbiz.AgentComposerDefaultsFieldPermissionModeID:
			settings.PermissionModeID = selected
		case preferencesbiz.AgentComposerDefaultsFieldReasoningEffort:
			settings.ReasoningEffort = selected
		case preferencesbiz.AgentComposerDefaultsFieldSpeed:
			settings.Speed = selected
		}
	}
	options, err := s.GetComposerOptions(ctx, ComposerOptionsInput{
		AgentTargetID:            agentTargetID,
		Provider:                 launch.Provider,
		Settings:                 settings,
		Section:                  ComposerOptionsSectionCore,
		IncludeCapabilityCatalog: boolPointer(false),
	})
	if err != nil {
		return err
	}
	for field, value := range patch {
		if value == nil {
			continue
		}
		selected := agentComposerDefaultsPatchText(value)
		switch field {
		case preferencesbiz.AgentComposerDefaultsFieldCodexSaverMode:
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("%w: codex saver mode must be boolean", ErrInvalidArgument)
			}
		case preferencesbiz.AgentComposerDefaultsFieldRTKSaverMode:
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("%w: rtk saver mode must be boolean", ErrInvalidArgument)
			}
		case preferencesbiz.AgentComposerDefaultsFieldModel:
			if providerTargetRefKind(launch.ProviderTargetRef) == "agent_extension" {
				observedModels, observed := s.liveComposerModelOptionsForTarget(
					launch.Provider,
					agentTargetID,
				)
				if err := validateComposerDefaultOption(field, selected, observed, observedModels); err != nil {
					return err
				}
			} else if err := s.validateComposerModelForCreate(ctx, launch.Provider, "", "", selected); err != nil {
				return err
			}
		case preferencesbiz.AgentComposerDefaultsFieldPermissionModeID:
			if !options.PermissionConfig.Configurable || !permissionModeConfigHasModeID(options.PermissionConfig, selected) {
				return fmt.Errorf("%w: permission mode is not supported by agent target", ErrInvalidArgument)
			}
		case preferencesbiz.AgentComposerDefaultsFieldReasoningEffort:
			if providerTargetRefKind(launch.ProviderTargetRef) == "agent_extension" {
				observedReasoning, observed := s.liveComposerReasoningOptionsForTarget(
					launch.Provider,
					agentTargetID,
				)
				if !observed {
					reasoningConfig := composerReasoningConfigForSelectedModel(options)
					observed = reasoningConfig.Configurable
					observedReasoning = reasoningConfig.Options
				}
				if err := validateComposerDefaultOption(field, selected, observed, observedReasoning); err != nil {
					return err
				}
			} else {
				reasoningConfig := composerReasoningConfigForSelectedModel(options)
				if err := validateComposerDefaultOption(field, selected, reasoningConfig.Configurable, reasoningConfig.Options); err != nil {
					return err
				}
			}
		case preferencesbiz.AgentComposerDefaultsFieldSpeed:
			if err := validateComposerDefaultOption(field, selected, options.SpeedConfig.Configurable, options.SpeedConfig.Options); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unsupported agent composer defaults field", ErrInvalidArgument)
		}
	}
	return nil
}

func agentComposerDefaultsPatchText(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case *string:
		if typed != nil {
			return strings.TrimSpace(*typed)
		}
	}
	return ""
}

func validateComposerDefaultOption(
	field string,
	selected string,
	configurable bool,
	options []ComposerConfigOptionValue,
) error {
	if !configurable {
		return fmt.Errorf("%w: %s is not configurable for agent target", ErrInvalidArgument, field)
	}
	if len(options) == 0 {
		return nil
	}
	for _, option := range options {
		if strings.TrimSpace(option.Value) == selected {
			return nil
		}
	}
	return fmt.Errorf("%w: %s value is not supported by agent target", ErrInvalidArgument, field)
}

func (s *Service) applyCreateSessionComposerDefaults(ctx context.Context, input *CreateSessionInput) error {
	if input == nil || s.AgentComposerDefaultsReader == nil {
		return nil
	}
	defaults, err := s.AgentComposerDefaultsReader.GetAgentComposerDefaultsForTarget(ctx, input.AgentTargetID)
	if err != nil {
		return fmt.Errorf("get agent composer defaults for create: %w", err)
	}
	if input.Model == nil && strings.TrimSpace(defaults.Model) != "" {
		input.Model = stringPointer(defaults.Model)
	}
	if input.PermissionModeID == nil && strings.TrimSpace(defaults.PermissionModeID) != "" {
		input.PermissionModeID = stringPointer(defaults.PermissionModeID)
	}
	if input.ReasoningEffort == nil && strings.TrimSpace(defaults.ReasoningEffort) != "" {
		input.ReasoningEffort = stringPointer(defaults.ReasoningEffort)
	}
	if input.Speed == nil && strings.TrimSpace(defaults.Speed) != "" {
		input.Speed = stringPointer(defaults.Speed)
	}
	if input.CodexSaverMode == nil && input.CodexSaverModeAllowed && composerProviderSupportsSaverSubagentMode(input.Provider) {
		input.CodexSaverMode = boolPointer(defaults.CodexSaverMode)
	}
	if input.RTKSaverMode == nil && input.RTKSaverModeAllowed && composerProviderSupportsRTKSaverMode(input.Provider) {
		input.RTKSaverMode = boolPointer(defaults.RTKSaverMode)
	}
	return nil
}

func (s *Service) validateExtensionComposerSettingsForCreate(
	ctx context.Context,
	workspaceID string,
	cwd string,
	input *CreateSessionInput,
	modelExplicit bool,
	permissionModeExplicit bool,
	reasoningEffortExplicit bool,
	useACPStartupPreferences bool,
	validateSettingsAtStartup bool,
) error {
	if input == nil || providerTargetRefKind(input.ProviderTargetRef) != "agent_extension" {
		return nil
	}
	settings := ComposerSettings{
		Model:            strings.TrimSpace(value(input.Model)),
		PermissionModeID: strings.TrimSpace(value(input.PermissionModeID)),
		ReasoningEffort:  strings.TrimSpace(value(input.ReasoningEffort)),
		Speed:            strings.TrimSpace(value(input.Speed)),
	}
	if !modelExplicit {
		// Persisted defaults may outlive an extension-owned model catalog. Let
		// Composer Options resolve the runtime's current model rather than
		// validating the retired preference as an explicit caller selection.
		settings.Model = ""
	}
	if !permissionModeExplicit {
		// Persisted defaults are fallback preferences, not caller selections.
		// Let Composer Options ignore a stale default and resolve runtime/profile
		// state instead of treating old data as an explicit invalid request.
		settings.PermissionModeID = ""
	}
	skipHiddenDiscovery := useACPStartupPreferences || (!modelExplicit && !reasoningEffortExplicit && settings.Speed == "" && settings.ReasoningEffort == "")
	if skipHiddenDiscovery && !useACPStartupPreferences && s.AgentComposerDefaultsReader != nil && strings.TrimSpace(input.AgentTargetID) != "" {
		defaults, err := s.AgentComposerDefaultsReader.GetAgentComposerDefaultsForTarget(ctx, strings.TrimSpace(input.AgentTargetID))
		if err != nil {
			return fmt.Errorf("get agent composer defaults for validation: %w", err)
		}
		if strings.TrimSpace(defaults.Model) != "" ||
			strings.TrimSpace(defaults.ReasoningEffort) != "" ||
			strings.TrimSpace(defaults.Speed) != "" {
			skipHiddenDiscovery = false
		}
	}
	options, err := s.GetComposerOptions(ctx, ComposerOptionsInput{
		AgentTargetID:                input.AgentTargetID,
		Provider:                     input.Provider,
		WorkspaceID:                  workspaceID,
		Cwd:                          cwd,
		Settings:                     settings,
		Section:                      ComposerOptionsSectionCore,
		IncludeCapabilityCatalog:     boolPointer(false),
		skipHiddenLiveModelDiscovery: skipHiddenDiscovery,
	})
	if err != nil {
		return err
	}
	if useACPStartupPreferences {
		// The reserved destination negotiates these preferences against its own
		// catalog. Avoid turning pre-start picker values into explicit settings.
		options.EffectiveSettings.Model = ""
		options.EffectiveSettings.ReasoningEffort = ""
	}
	if !modelExplicit {
		resolved := strings.TrimSpace(options.EffectiveSettings.Model)
		if resolved == "" {
			input.Model = nil
		} else {
			input.Model = stringPointer(resolved)
		}
	}
	if !permissionModeExplicit {
		resolved := strings.TrimSpace(options.EffectiveSettings.PermissionModeID)
		if resolved == "" {
			input.PermissionModeID = nil
		} else {
			input.PermissionModeID = stringPointer(resolved)
		}
	}
	if !reasoningEffortExplicit {
		resolved := strings.TrimSpace(options.EffectiveSettings.ReasoningEffort)
		settings.ReasoningEffort = resolved
		if resolved == "" {
			input.ReasoningEffort = nil
		} else {
			input.ReasoningEffort = stringPointer(resolved)
		}
	}
	if !validateSettingsAtStartup {
		if err := validateExtensionComposerModelForCreate(settings.Model, options); err != nil {
			return err
		}
	}
	if permissionModeExplicit && settings.PermissionModeID != "" &&
		(!options.PermissionConfig.Configurable ||
			!permissionModeConfigHasModeID(options.PermissionConfig, settings.PermissionModeID)) {
		available := make([]string, 0, len(options.PermissionConfig.Modes))
		for _, mode := range options.PermissionConfig.Modes {
			available = append(available, strings.TrimSpace(mode.ID))
		}
		return &UnsupportedPermissionModeIDError{
			AgentTargetID:              strings.TrimSpace(input.AgentTargetID),
			PermissionModeID:           settings.PermissionModeID,
			AvailablePermissionModeIDs: available,
		}
	}
	if !validateSettingsAtStartup {
		if err := validateExtensionComposerOption(
			preferencesbiz.AgentComposerDefaultsFieldReasoningEffort,
			settings.ReasoningEffort,
			composerReasoningConfigForSelectedModel(options),
		); err != nil {
			return err
		}
	}
	return validateExtensionComposerOption(
		preferencesbiz.AgentComposerDefaultsFieldSpeed,
		settings.Speed,
		options.SpeedConfig,
	)
}

func validateExtensionComposerModelForCreate(selected string, options ComposerOptions) error {
	// A live extension model catalog can still be loading after the bounded
	// Composer wait. In that case the target has not said model selection is
	// unsupported; allow the already requested model through to the runtime.
	// Once any authoritative options are available, keep the ordinary strict
	// membership validation.
	if options.liveModelDiscoveryPending && !composerConfigHasAdvertisedOptions(options.ModelConfig) {
		return nil
	}
	return validateExtensionComposerOption(
		preferencesbiz.AgentComposerDefaultsFieldModel,
		selected,
		options.ModelConfig,
	)
}

func composerConfigHasAdvertisedOptions(config ComposerConfigOption) bool {
	for _, option := range config.Options {
		if !option.Requested && strings.TrimSpace(option.Value) != "" {
			return true
		}
	}
	return false
}

func composerReasoningConfigForSelectedModel(options ComposerOptions) ComposerConfigOption {
	model := strings.TrimSpace(options.EffectiveSettings.Model)
	if profile, advertised := options.ReasoningOptionsByModel[model]; advertised {
		return ComposerConfigOption{
			Configurable: len(profile.Options) > 0,
			CurrentValue: strings.TrimSpace(options.EffectiveSettings.ReasoningEffort),
			DefaultValue: strings.TrimSpace(profile.DefaultValue),
			Options:      cloneComposerConfigOptionValues(profile.Options),
		}
	}
	return options.ReasoningConfig
}

func validateExtensionComposerOption(
	field string,
	selected string,
	config ComposerConfigOption,
) error {
	selected = strings.TrimSpace(selected)
	if selected == "" {
		return nil
	}
	if !config.Configurable || len(config.Options) == 0 {
		return fmt.Errorf("%w: %s is not configurable for agent target", ErrInvalidArgument, field)
	}
	for _, option := range config.Options {
		if strings.TrimSpace(option.Value) == selected {
			return nil
		}
	}
	return fmt.Errorf("%w: %s value is not supported by agent target", ErrInvalidArgument, field)
}
