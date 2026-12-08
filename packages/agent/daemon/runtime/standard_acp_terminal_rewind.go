package agentruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const acpTerminalRewindContextKey = "acpTerminalRewind"

func persistedACPTerminalRewind(source Session) bool {
	agent, _ := source.RuntimeContext["agent"].(map[string]any)
	return !source.IsSideConversation() && strings.TrimSpace(source.ProviderSessionID) != "" &&
		(source.Provider == "acp:qoder" || source.Provider == "acp:antigravity") &&
		agent[acpTerminalRewindContextKey] == true
}

func acpTerminalRewindCapabilities() SessionForkCapabilities {
	return SessionForkCapabilities{
		DriverKind: "acp-terminal-rewind", DriverVersion: "1", StateBindingMode: "provider_owned", ThroughTurn: true,
	}
}

// ACPBranchRewind uses a native CLI to create or shorten a separate child.
// Distance is counted from the current picker row to the first discarded user
// message. An exact fork uses ThroughMessageID instead of picker navigation.
type ACPBranchRewind func(ctx context.Context, input ACPBranchRewindInput) (string, error)

type ACPBranchRewindInput struct {
	Process          ProcessSpec
	SourceSessionID  string
	ChildSessionID   string
	ThroughMessageID string
	Distance         int
}

func (a *standardACPAdapter) runtimeAgentInfo(initialize json.RawMessage) map[string]any {
	info := acpAgentRuntimeInfo(initialize)
	if a.supportsTerminalRewind(initialize) {
		info[acpTerminalRewindContextKey] = true
	}
	return info
}

func (a *standardACPAdapter) supportsTerminalRewind(initialize json.RawMessage) bool {
	if a.config.branchRewind == nil {
		return false
	}
	var result map[string]any
	if json.Unmarshal(initialize, &result) != nil {
		return false
	}
	name := asString(acpAgentInfo(initialize)["name"])
	switch a.config.provider {
	case "acp:qoder":
		if name != "qoder-cli" {
			return false
		}
	case "acp:antigravity":
		if name != "Antigravity ACP Server" {
			return false
		}
	default:
		return false
	}
	return sessionCapabilitySupported(result, "fork") && sessionCapabilitySupported(result, "close") &&
		(sessionCapabilitySupported(result, "load") || truthyNested(result, "agentCapabilities", "loadSession"))
}

func acpRewindTurnDigest(user, assistant string) string {
	if strings.TrimSpace(user) == "" || strings.TrimSpace(assistant) == "" {
		return ""
	}
	body, _ := json.Marshal([2]string{strings.TrimSpace(user), strings.TrimSpace(assistant)})
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func acpRewindHasPrefix(history, prefix []string) bool {
	return len(prefix) > 0 && len(history) >= len(prefix) && slices.Equal(history[:len(prefix)], prefix)
}

func acpRewindPromptText(content []map[string]any) string {
	var text strings.Builder
	for _, block := range content {
		if asString(block["type"]) != "text" {
			return ""
		}
		text.WriteString(asString(block["text"]))
	}
	return text.String()
}

type acpRewindTurnBinding struct {
	TurnDigest string `json:"turnDigest"`
}

func readACPRewindTurnBinding(raw json.RawMessage) string {
	var binding acpRewindTurnBinding
	if json.Unmarshal(raw, &binding) != nil || len(binding.TurnDigest) != sha256.Size*2 {
		return ""
	}
	if _, err := hex.DecodeString(binding.TurnDigest); err != nil {
		return ""
	}
	return binding.TurnDigest
}

type acpRewindReplay struct {
	digests      []string
	assistantIDs []string
}

func (a *standardACPAdapter) readACPRewindHistory(ctx context.Context, client *acpClient, cwd, id string) (acpRewindReplay, error) {
	var history acpRewindReplay
	var user, assistant strings.Builder
	var assistantID string
	flush := func() {
		if user.Len() != 0 {
			history.digests = append(history.digests, acpRewindTurnDigest(user.String(), assistant.String()))
			history.assistantIDs = append(history.assistantIDs, assistantID)
		}
		user.Reset()
		assistant.Reset()
		assistantID = ""
	}
	_, err := client.CallWithTimeout(ctx, a.startupCallTimeout(), acpMethodLoadSession, map[string]any{
		"sessionId": id, "cwd": standardACPProtocolCWD(cwd), "mcpServers": []any{},
	}, func(_ context.Context, message acpMessage) error {
		update, ok := acpForkUpdateForSession(message, id)
		if !ok {
			return nil
		}
		switch update.Update.Kind {
		case "user_message_chunk":
			if assistant.Len() != 0 {
				flush()
			}
			if update.Update.Content.Type != "text" {
				return ErrSessionForkUnsupported
			}
			user.WriteString(update.Update.Content.Text)
		case "agent_message_chunk":
			if update.Update.Content.Type == "text" {
				assistant.WriteString(update.Update.Content.Text)
				assistantID = update.Update.MessageID
			}
		}
		return nil
	})
	flush()
	if err != nil {
		return history, err
	}
	return history, nil
}

func (a *standardACPAdapter) forkThroughTerminal(ctx context.Context, input SessionForkInput) (SessionForkResult, error) {
	source := input.Source
	prefix := make([]string, 0, len(input.SourceProviderTurnBindings))
	for _, binding := range input.SourceProviderTurnBindings {
		digest := readACPRewindTurnBinding(binding.ProviderTurnBindingJSON)
		if digest == "" {
			return sessionForkNotStarted(), ErrSessionForkUnsupported
		}
		prefix = append(prefix, digest)
	}
	if source.ProviderSessionID == "" || len(prefix) == 0 || input.ProviderTurnID == "" ||
		prefix[len(prefix)-1] != readACPRewindTurnBinding(input.ProviderTurnBindingJSON) {
		return sessionForkNotStarted(), ErrSessionForkUnsupported
	}
	client, initialized, err := a.startInitializedClient(ctx, source)
	if err != nil {
		return sessionForkNotStarted(), err
	}
	defer client.Close()
	if !a.supportsTerminalRewind(initialized) {
		return sessionForkNotStarted(), ErrSessionForkUnsupported
	}
	native := ACPBranchRewindInput{
		SourceSessionID: source.ProviderSessionID,
		Process: ProcessSpec{
			Provider: a.config.provider, CWD: source.CWD, Command: append([]string(nil), a.config.command...),
			Env: append(a.config.env(source), source.Env...),
		},
	}
	if a.config.provider == "acp:qoder" {
		history, err := a.readACPRewindHistory(ctx, client, source.CWD, source.ProviderSessionID)
		if err != nil || !acpRewindHasPrefix(history.digests, prefix) {
			return sessionForkNotStarted(), errors.Join(errors.New("could not verify the Qoder rewind source prefix"), err)
		}
		native.ThroughMessageID = history.assistantIDs[len(prefix)-1]
		if native.ThroughMessageID == "" {
			return sessionForkNotStarted(), errors.New("the Qoder rewind boundary has no provider message ID")
		}
	} else {
		raw, err := client.CallNoHandlerWithTimeout(ctx, a.startupCallTimeout(), "session/fork", map[string]any{
			"sessionId": source.ProviderSessionID, "cwd": standardACPProtocolCWD(source.CWD), "mcpServers": []any{},
		})
		if err != nil {
			return sessionForkUnknown(), err
		}
		var child struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(raw, &child) != nil || child.SessionID == "" || child.SessionID == source.ProviderSessionID {
			return sessionForkUnknown(), errors.New("ACP rewind fork returned an invalid child session")
		}
		native.ChildSessionID = child.SessionID
		if err := closeACPRewindChild(ctx, client, child.SessionID); err != nil {
			return sessionForkUnknown(), err
		}
		whole, err := a.readACPRewindHistory(ctx, client, source.CWD, child.SessionID)
		closeErr := closeACPRewindChild(ctx, client, child.SessionID)
		// An incomplete turn cannot be counted reliably in Antigravity's picker.
		if err != nil || closeErr != nil || slices.Contains(whole.digests, "") || !acpRewindHasPrefix(whole.digests, prefix) {
			return sessionForkUnknown(), errors.Join(errors.New("ACP rewind clone prefix could not be verified"), err, closeErr)
		}
		native.Distance = len(whole.digests) - len(prefix)
	}
	child := native.ChildSessionID
	if native.ThroughMessageID != "" || native.Distance > 0 {
		if err := client.Close(); err != nil {
			return sessionForkUnknown(), err
		}
		child, err = a.config.branchRewind(ctx, native)
		if err != nil {
			return sessionForkUnknown(), err
		}
		client, _, err = a.startInitializedClient(ctx, source)
		if err != nil {
			return sessionForkUnknown(), err
		}
		defer client.Close()
	}
	if child == "" || child == source.ProviderSessionID {
		return sessionForkUnknown(), errors.New("native rewind returned an invalid child session")
	}
	defer func() { _ = closeACPRewindChild(ctx, client, child) }()
	history, err := a.readACPRewindHistory(ctx, client, source.CWD, child)
	if err != nil || !slices.Equal(history.digests, prefix) {
		return sessionForkUnknown(), errors.Join(errors.New("ACP rewind child did not retain the requested prefix"), err)
	}
	return SessionForkResult{
		ProviderSessionID: child, ForkedFromProviderSessionID: source.ProviderSessionID,
		ThroughProviderTurnID: input.ProviderTurnID, TargetProviderTurnBindings: input.SourceProviderTurnBindings,
		StateBindingMode: "provider_owned", StateBindingReceipt: child, DeliveryDisposition: SessionForkDeliveryAccepted,
	}, nil
}

func closeACPRewindChild(ctx context.Context, client *acpClient, id string) error {
	_, err := client.CallNoHandlerWithTimeout(context.WithoutCancel(ctx), acpCloseCallTimeout, acpMethodCloseSession,
		map[string]any{"sessionId": id})
	return err
}
