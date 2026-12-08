package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
)

type acpStartupPreferencesKey struct{}

type acpStartupPreferences struct {
	agentSessionID  string
	model           string
	reasoningEffort string
}

// WithACPStartupPreferences supplies remembered settings for one new session.
// The ACP adapter considers them against session/new's live configuration.
func WithACPStartupPreferences(ctx context.Context, agentSessionID, model, reasoningEffort string) context.Context {
	return context.WithValue(ctx, acpStartupPreferencesKey{}, acpStartupPreferences{
		agentSessionID: agentSessionID, model: model, reasoningEffort: reasoningEffort,
	})
}

func (a *standardACPAdapter) applySessionConfigOptions(
	ctx context.Context,
	client *acpClient,
	session Session,
	startResult json.RawMessage,
) error {
	settings := session.SettingsValue()
	if validate := a.config.validateSettings; validate != nil {
		if err := validate(session, SessionSettingsPatch{}); err != nil {
			return fmt.Errorf("agent session ACP startup settings are invalid: %w", err)
		}
	}
	supported := acpConfigOptionIDs(startResult)
	modelsAPI := acpModelsResultPresent(startResult) && !supported["model"]
	if len(supported) == 0 && !modelsAPI {
		a.logStandardACPStartupDiagnostics("config_options.skipped", map[string]any{
			"room_id":             session.RoomID,
			"agent_session_id":    session.AgentSessionID,
			"provider_session_id": session.ProviderSessionID,
			"reason":              "none_supported",
		})
		return nil
	}
	a.logStandardACPStartupDiagnostics("config_options.start", map[string]any{
		"room_id":              session.RoomID,
		"agent_session_id":     session.AgentSessionID,
		"provider_session_id":  session.ProviderSessionID,
		"supported_option_ids": acpConfigOptionIDList(startResult),
		"model_requested":      strings.TrimSpace(settings.Model) != "",
		"effort_requested":     strings.TrimSpace(settings.ReasoningEffort) != "",
	})
	// A requested model is identity-bearing launch intent. If the agent rejects
	// it, continuing on its default would make the visible selection disagree
	// with the provider request. Other non-identity settings remain best-effort.
	modelConfigID := a.effectiveModelConfigOptionID()
	preferences, _ := ctx.Value(acpStartupPreferencesKey{}).(acpStartupPreferences)
	if preferences.agentSessionID != session.AgentSessionID {
		preferences = acpStartupPreferences{}
	}
	if settings.Model == "" &&
		a.sessionConfigOptionAdvertisesValue(session.AgentSessionID, modelConfigID, preferences.model) {
		settings.Model = preferences.model
	}
	if settings.ReasoningEffort == "" && a.config.setModelReasoningEffortMeta {
		// setSessionModel resolves the preference against the selected model's
		// advertised reasoning values before sending it in the model request.
		settings.ReasoningEffort = preferences.reasoningEffort
	}
	session.Settings = &settings
	modelSet := false
	if model := strings.TrimSpace(settings.Model); model != "" && modelConfigID != "" &&
		(supported[modelConfigID] || (modelConfigID == "model" && modelsAPI)) {
		modelAlreadySelected := a.sessionConfigOptionMatches(session.AgentSessionID, modelConfigID, model)
		if !modelAlreadySelected {
			var err error
			if modelsAPI && modelConfigID == "model" {
				err = a.setSessionModel(ctx, client, session, model)
			} else {
				err = a.setSessionConfigOption(ctx, client, session, modelConfigID, model)
			}
			if err != nil {
				return fmt.Errorf("agent session ACP model configuration failed: %w", err)
			}
			modelSet = modelsAPI && modelConfigID == "model"
		}
		a.updateSessionConfigOption(session.AgentSessionID, modelConfigID, model)
	}
	reasoning := strings.TrimSpace(settings.ReasoningEffort)
	reasoningConfigID := a.effectiveReasoningConfigOptionID(supported)
	if reasoning == "" && a.sessionConfigOptionAdvertisesValue(session.AgentSessionID, reasoningConfigID, preferences.reasoningEffort) {
		// A model change can replace the list of reasoning options.
		reasoning = preferences.reasoningEffort
	}
	if reasoning != "" {
		if a.config.setModelReasoningEffortMeta {
			model := strings.TrimSpace(settings.Model)
			if model == "" {
				model = a.sessionCurrentModelID(session.AgentSessionID)
			}
			effort, advertised := a.sessionModelReasoningEffort(session.AgentSessionID, model, reasoning)
			if !modelSet && advertised && effort != "" {
				if err := a.setSessionModel(ctx, client, session, model); err != nil {
					a.logStartupConfigOptionRejected(session, "model._meta.reasoningEffort", reasoning, err)
				}
			}
		} else if reasoningConfigID == "" {
			a.logStandardACPStartupDiagnostics("config_options.reasoning.skipped", map[string]any{
				"room_id":              session.RoomID,
				"agent_session_id":     session.AgentSessionID,
				"provider_session_id":  session.ProviderSessionID,
				"supported_option_ids": acpConfigOptionIDList(startResult),
			})
		} else if a.sessionConfigOptionMatches(session.AgentSessionID, reasoningConfigID, reasoning) {
			a.updateSessionConfigOption(session.AgentSessionID, reasoningConfigID, reasoning)
		} else if err := a.setSessionConfigOption(ctx, client, session, reasoningConfigID, reasoning); err != nil {
			a.logStartupConfigOptionRejected(session, reasoningConfigID, reasoning, err)
		} else {
			a.updateSessionConfigOption(session.AgentSessionID, reasoningConfigID, reasoning)
		}
	}
	if speed := strings.TrimSpace(settings.Speed); speed != "" && supported["fast"] {
		if a.sessionConfigOptionMatches(session.AgentSessionID, "fast", speed) {
			a.updateSessionConfigOption(session.AgentSessionID, "fast", speed)
		} else if err := a.setSessionConfigOption(ctx, client, session, "fast", speed); err != nil {
			return fmt.Errorf("agent session ACP fast configuration failed: %w", err)
		} else {
			a.updateSessionConfigOption(session.AgentSessionID, "fast", speed)
		}
	}
	a.logStandardACPStartupDiagnostics("config_options.succeeded", map[string]any{
		"room_id":             session.RoomID,
		"agent_session_id":    session.AgentSessionID,
		"provider_session_id": session.ProviderSessionID,
	})
	return nil
}

func (a *standardACPAdapter) logStartupConfigOptionRejected(
	session Session,
	configID string,
	value string,
	err error,
) {
	slog.Warn("agent session ACP startup config option rejected; continuing on agent default",
		"event", "agent_session.acp.config_option.rejected",
		"provider", a.config.provider,
		"adapter", a.config.adapterName,
		"room_id", session.RoomID,
		"agent_session_id", session.AgentSessionID,
		"provider_session_id", session.ProviderSessionID,
		"config_id", configID,
		"value", value,
		"error", err.Error(),
	)
}
