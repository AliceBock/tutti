package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const acpMessageForkContextKey = "acpMessageFork"

func (*standardACPAdapter) forkBindsAtCompletion() {}

type acpMessageForkBinding struct {
	SchemaVersion int    `json:"schemaVersion"`
	MessageID     string `json:"messageId"`
}

// OpenMA exposes an inclusive, exact message boundary through ACP metadata.
// Merely advertising session/fork allows whole-session copies and is insufficient.
func supportsACPMessageFork(raw json.RawMessage) bool {
	var result map[string]any
	if json.Unmarshal(raw, &result) != nil ||
		asString(acpAgentInfo(raw)["name"]) != "dsh-acp" ||
		!sessionCapabilitySupported(result, "fork") ||
		!sessionCapabilitySupported(result, "close") {
		return false
	}
	agent, _ := result["agentCapabilities"].(map[string]any)
	meta, _ := agent["_meta"].(map[string]any)
	jetbrains, _ := meta["jetbrains"].(map[string]any)
	air, _ := jetbrains["air"].(map[string]any)
	fork, _ := air["fork"].(map[string]any)
	return fork["version"] == float64(1) && fork["inclusive"] == true &&
		(sessionCapabilitySupported(result, "load") || truthyNested(result, "agentCapabilities", "loadSession"))
}

func acpAgentRuntimeInfo(initialize json.RawMessage) map[string]any {
	info := acpAgentInfo(initialize)
	if supportsACPMessageFork(initialize) {
		info[acpMessageForkContextKey] = true
	}
	return info
}

func (a *standardACPAdapter) ForkCapabilities(_ context.Context, source Session) (SessionForkCapabilities, error) {
	if a == nil || source.IsSideConversation() {
		return SessionForkCapabilities{}, nil
	}
	supported := persistedACPMessageFork(source)
	terminal := persistedACPTerminalRewind(source)
	a.mu.Lock()
	if live := a.sessions[source.AgentSessionID]; live != nil && live.providerSessionID == source.ProviderSessionID {
		supported = live.agentInfo[acpMessageForkContextKey] == true
		terminal = live.agentInfo[acpTerminalRewindContextKey] == true
	}
	a.mu.Unlock()
	if terminal && a.config.branchRewind != nil && source.ProviderSessionID != "" {
		return acpTerminalRewindCapabilities(), nil
	}
	if !supported {
		return SessionForkCapabilities{}, nil
	}
	return acpMessageForkCapabilities(), nil
}

func persistedACPMessageFork(source Session) bool {
	info, _ := source.RuntimeContext["agent"].(map[string]any)
	return !source.IsSideConversation() && strings.TrimSpace(source.ProviderSessionID) != "" &&
		info[acpMessageForkContextKey] == true
}

func acpMessageForkCapabilities() SessionForkCapabilities {
	return SessionForkCapabilities{
		DriverKind:       "acp-message-fork",
		DriverVersion:    "1",
		StateBindingMode: "provider_owned",
		ThroughTurn:      true,
	}
}

func (a *standardACPAdapter) CanForkProviderTurn(_ context.Context, input ProviderTurnForkabilityInput) (bool, error) {
	if a.config.branchRewind != nil {
		return strings.TrimSpace(input.ProviderTurnID) != "" && readACPRewindTurnBinding(input.ProviderTurnBindingJSON) != "", nil
	}
	_, ok := readACPMessageForkBinding(input.ProviderTurnBindingJSON)
	return strings.TrimSpace(input.ProviderTurnID) != "" && ok, nil
}

func (*standardACPAdapter) WriteProviderTurnBinding(input ProviderTurnBindingWriteInput) (json.RawMessage, error) {
	return writeACPMessageForkBinding(asString(input.Payload["messageId"])), nil
}

func readACPMessageForkBinding(raw json.RawMessage) (acpMessageForkBinding, bool) {
	var binding acpMessageForkBinding
	if json.Unmarshal(raw, &binding) != nil || binding.SchemaVersion != providerTurnBindingSchemaVersion {
		return binding, false
	}
	_, ok := acpMessageTurnKey(binding.MessageID)
	return binding, ok
}

func writeACPMessageForkBinding(messageID string) json.RawMessage {
	if _, ok := acpMessageTurnKey(messageID); !ok {
		return nil
	}
	raw, _ := json.Marshal(acpMessageForkBinding{
		SchemaVersion: providerTurnBindingSchemaVersion,
		MessageID:     messageID,
	})
	return raw
}

func acpMessageTurnKey(messageID string) (string, bool) {
	turn, step, ok := strings.Cut(messageID, ":")
	return turn, ok && turn != "" && step != "" && !strings.Contains(step, ":")
}

type acpMessageForkUpdate struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		Kind      string `json:"sessionUpdate"`
		MessageID string `json:"messageId"`
		Content   struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"update"`
}

func acpForkUpdateForSession(message acpMessage, sessionID string) (acpMessageForkUpdate, bool) {
	var update acpMessageForkUpdate
	if message.Method != acpMethodUpdate || json.Unmarshal(message.Params, &update) != nil {
		return update, false
	}
	return update, update.SessionID == sessionID
}

func (a *standardACPAdapter) Fork(ctx context.Context, input SessionForkInput) (SessionForkResult, error) {
	if a.config.branchRewind != nil {
		return a.forkThroughTerminal(ctx, input)
	}
	notStarted := sessionForkNotStarted()
	source := input.Source
	expected := make([]string, 0, len(input.SourceProviderTurnBindings))
	for _, sourceBinding := range input.SourceProviderTurnBindings {
		binding, ok := readACPMessageForkBinding(sourceBinding.ProviderTurnBindingJSON)
		if !ok {
			return notStarted, ErrSessionForkUnsupported
		}
		expected = append(expected, binding.MessageID)
	}
	binding, ok := readACPMessageForkBinding(input.ProviderTurnBindingJSON)
	if !ok || source.ProviderSessionID == "" || strings.TrimSpace(input.ProviderTurnID) == "" ||
		len(expected) == 0 || expected[len(expected)-1] != binding.MessageID {
		return notStarted, ErrSessionForkUnsupported
	}
	client, initialize, err := a.startInitializedClient(ctx, source)
	if err != nil {
		return notStarted, err
	}
	defer client.Close()
	if !supportsACPMessageFork(initialize) {
		return notStarted, ErrSessionForkUnsupported
	}

	params := map[string]any{
		"sessionId":  source.ProviderSessionID,
		"cwd":        standardACPProtocolCWD(source.CWD),
		"mcpServers": []any{},
		"_meta": map[string]any{"jetbrains": map[string]any{"air": map[string]any{"fork": map[string]any{
			"version": 1, "messageId": binding.MessageID,
		}}}},
	}
	raw, err := client.CallNoHandlerWithTimeout(ctx, a.startupCallTimeout(), "session/fork", params)
	if err != nil {
		var rpcError *acpCallError
		if errors.As(err, &rpcError) && (rpcError.Err.Code == -32601 || rpcError.Err.Code == -32602) {
			return SessionForkResult{DeliveryDisposition: SessionForkDeliveryRejected}, err
		}
		return sessionForkUnknown(), err
	}
	var response struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(raw, &response) != nil || response.SessionID == "" || response.SessionID == source.ProviderSessionID {
		return sessionForkUnknown(), errors.New("ACP message fork returned an invalid child session")
	}
	closeChild := func() error {
		_, closeErr := client.CallNoHandlerWithTimeout(context.WithoutCancel(ctx), acpCloseCallTimeout,
			acpMethodCloseSession, map[string]any{"sessionId": response.SessionID})
		return closeErr
	}
	// Flush the newly seeded provider session before reading its durable prefix.
	if err := closeChild(); err != nil {
		return sessionForkUnknown(), fmt.Errorf("close ACP fork to flush history: %w", err)
	}
	defer func() { _ = closeChild() }()
	targetBindings, err := a.readACPMessageForkBindings(ctx, client, source.CWD, response.SessionID, expected)
	if err != nil {
		return sessionForkUnknown(), err
	}
	return SessionForkResult{
		ProviderSessionID:           response.SessionID,
		ForkedFromProviderSessionID: source.ProviderSessionID,
		ThroughProviderTurnID:       input.ProviderTurnID,
		TargetProviderTurnBindings:  targetBindings,
		StateBindingMode:            "provider_owned",
		StateBindingReceipt:         response.SessionID,
		DeliveryDisposition:         SessionForkDeliveryAccepted,
	}, nil
}

func (a *standardACPAdapter) readACPMessageForkBindings(ctx context.Context, client *acpClient, cwd, sessionID string, expected []string) ([]SessionForkProviderTurnBinding, error) {
	seen := make(map[string]struct{})
	var newestMessageID string
	_, err := client.CallWithTimeout(ctx, a.startupCallTimeout(), acpMethodLoadSession, map[string]any{
		"sessionId": sessionID, "cwd": standardACPProtocolCWD(cwd), "mcpServers": []any{},
	}, func(_ context.Context, message acpMessage) error {
		update, ok := acpForkUpdateForSession(message, sessionID)
		if !ok || update.Update.Kind != "agent_message_chunk" || update.Update.Content.Type != "text" || update.Update.Content.Text == "" {
			return nil
		}
		id := update.Update.MessageID
		if _, ok := acpMessageTurnKey(id); ok {
			newestMessageID = id
			seen[id] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read ACP fork history: %w", err)
	}
	if newestMessageID != expected[len(expected)-1] {
		return nil, errors.New("ACP fork did not end at the requested assistant message")
	}
	bindings := make([]SessionForkProviderTurnBinding, 0, len(expected))
	for _, messageID := range expected {
		if _, observed := seen[messageID]; !observed {
			return nil, errors.New("ACP fork omitted a bound source message")
		}
		bindings = append(bindings, SessionForkProviderTurnBinding{
			ProviderTurnID:          "acp-message:" + messageID,
			ProviderTurnBindingJSON: writeACPMessageForkBinding(messageID),
		})
	}
	return bindings, nil
}
