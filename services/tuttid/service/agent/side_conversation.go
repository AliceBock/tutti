package agent

import (
	"context"
	"strings"

	agentruntime "github.com/tutti-os/tutti/packages/agent/daemon/runtime"
	agenthost "github.com/tutti-os/tutti/packages/agent/host"
	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

// SideConversation is a runtime-only projection. It must never be converted
// to, or persisted as, a canonical Session.
type SideConversation struct {
	WorkspaceID          string
	SourceAgentSessionID string
	SideAgentSessionID   string
	Provider             string
	Model                string
	Status               string
	Capabilities         agenthost.SideConversationCapabilities
}

type OpenSideConversationInput struct {
	SideAgentSessionID string
	RequestID          string
	Model              string
}

type SendSideConversationInput struct {
	TurnID         string
	ClientSubmitID string
	Content        []PromptContentBlock
	DisplayPrompt  string
}

func (s *Service) ResolveSideConversation(
	ctx context.Context,
	workspaceID string,
	sourceAgentSessionID string,
) (agenthost.SideConversationCapabilities, error) {
	if err := requireBotSessionAdmission(ctx, workspaceID, sourceAgentSessionID); err != nil {
		return agenthost.SideConversationCapabilities{}, err
	}
	workspaceID = strings.TrimSpace(workspaceID)
	sourceAgentSessionID = strings.TrimSpace(sourceAgentSessionID)
	if workspaceID == "" || sourceAgentSessionID == "" {
		return agenthost.SideConversationCapabilities{}, ErrInvalidArgument
	}
	return s.ApplicationHost().ResolveSideConversation(
		ctx,
		workspaceID,
		sourceAgentSessionID,
	)
}

func (s *Service) OpenSideConversation(
	ctx context.Context,
	workspaceID string,
	sourceAgentSessionID string,
	input OpenSideConversationInput,
) (SideConversation, error) {
	if err := requireBotSessionAdmission(ctx, workspaceID, sourceAgentSessionID); err != nil {
		return SideConversation{}, err
	}
	if err := requireBotSessionAdmission(ctx, workspaceID, input.SideAgentSessionID); err != nil {
		return SideConversation{}, err
	}
	workspaceID = strings.TrimSpace(workspaceID)
	sourceAgentSessionID = strings.TrimSpace(sourceAgentSessionID)
	input.SideAgentSessionID = strings.TrimSpace(input.SideAgentSessionID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	if workspaceID == "" || sourceAgentSessionID == "" ||
		input.SideAgentSessionID == "" || input.RequestID == "" {
		return SideConversation{}, ErrInvalidArgument
	}
	if referenceContext := s.sideConversationReferenceContext(ctx, workspaceID, sourceAgentSessionID); referenceContext != "" {
		ctx = agentruntime.WithSideConversationReferenceContext(ctx, referenceContext)
	}
	result, err := s.ApplicationHost().OpenSideConversation(
		ctx,
		agenthost.OpenSideConversationInput{
			WorkspaceID:          workspaceID,
			SourceAgentSessionID: sourceAgentSessionID,
			SideAgentSessionID:   input.SideAgentSessionID,
			RequestID:            input.RequestID,
			Model:                input.Model,
		},
	)
	if err != nil {
		return SideConversation{}, err
	}
	model := ""
	if result.Session.Settings != nil {
		model = result.Session.Settings.Model
	}
	return SideConversation{
		Model:                model,
		WorkspaceID:          result.Session.WorkspaceID,
		SourceAgentSessionID: result.Session.SourceAgentSessionID,
		SideAgentSessionID:   result.Session.ID,
		Provider:             result.Session.Provider,
		Status:               result.Session.Status,
		Capabilities:         result.Capabilities,
	}, nil
}

func (s *Service) UpdateSideConversationModel(ctx context.Context, workspaceID, sideID, model string) (string, error) {
	return s.ApplicationHost().UpdateSideConversationModel(ctx, workspaceID, sideID, model)
}

func (s *Service) SendSideConversation(
	ctx context.Context,
	workspaceID string,
	sideAgentSessionID string,
	input SendSideConversationInput,
) (agenthost.RuntimeExecResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	sideAgentSessionID = strings.TrimSpace(sideAgentSessionID)
	input.TurnID = strings.TrimSpace(input.TurnID)
	input.ClientSubmitID = strings.TrimSpace(input.ClientSubmitID)
	if workspaceID == "" || sideAgentSessionID == "" ||
		input.TurnID == "" || input.ClientSubmitID == "" ||
		len(input.Content) == 0 {
		return agenthost.RuntimeExecResult{}, ErrInvalidArgument
	}
	return s.ApplicationHost().SendSideConversation(ctx, agenthost.RuntimeExecInput{
		WorkspaceID:    workspaceID,
		AgentSessionID: sideAgentSessionID,
		TurnID:         input.TurnID,
		ClientSubmitID: input.ClientSubmitID,
		Content:        append([]PromptContentBlock(nil), input.Content...),
		DisplayPrompt:  input.DisplayPrompt,
	})
}

func (s *Service) CancelSideConversation(
	ctx context.Context,
	workspaceID string,
	sideAgentSessionID string,
	turnID string,
) (agenthost.RuntimeCancelResult, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	sideAgentSessionID = strings.TrimSpace(sideAgentSessionID)
	turnID = strings.TrimSpace(turnID)
	if workspaceID == "" || sideAgentSessionID == "" || turnID == "" {
		return agenthost.RuntimeCancelResult{}, ErrInvalidArgument
	}
	return s.ApplicationHost().CancelSideConversation(
		ctx,
		workspaceID,
		sideAgentSessionID,
		turnID,
		"user_requested",
	)
}

func (s *Service) SubmitSideConversationInteractive(
	ctx context.Context,
	input agenthost.RuntimeSubmitInteractiveInput,
) (agenthost.RuntimeSubmitInteractiveResult, error) {
	input.WorkspaceID = strings.TrimSpace(input.WorkspaceID)
	input.RootAgentSessionID = strings.TrimSpace(input.RootAgentSessionID)
	input.AgentSessionID = strings.TrimSpace(input.AgentSessionID)
	input.TurnID = strings.TrimSpace(input.TurnID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	if input.WorkspaceID == "" || input.AgentSessionID == "" ||
		input.RootAgentSessionID != input.AgentSessionID ||
		input.TurnID == "" || input.RequestID == "" {
		return agenthost.RuntimeSubmitInteractiveResult{}, ErrInvalidArgument
	}
	return s.ApplicationHost().SubmitSideConversationInteractive(ctx, input)
}

func (s *Service) CloseSideConversation(
	ctx context.Context,
	workspaceID string,
	sideAgentSessionID string,
) error {
	workspaceID = strings.TrimSpace(workspaceID)
	sideAgentSessionID = strings.TrimSpace(sideAgentSessionID)
	if workspaceID == "" || sideAgentSessionID == "" {
		return ErrInvalidArgument
	}
	return s.ApplicationHost().CloseSideConversation(
		ctx,
		workspaceID,
		sideAgentSessionID,
	)
}

const (
	sideReferenceMessageLimit      = 24
	sideReferencePerMessageMaxRune = 1200
	sideReferenceTotalMaxRune      = 8000
)

func (s *Service) sideConversationReferenceContext(
	ctx context.Context,
	workspaceID string,
	sourceAgentSessionID string,
) string {
	if s == nil {
		return ""
	}
	page, err := s.ListMessages(ctx, workspaceID, sourceAgentSessionID, ListMessagesInput{
		Limit: sideReferenceMessageLimit,
		Order: agentactivitybiz.MessageOrderDesc,
	})
	if err != nil || len(page.Messages) == 0 {
		return ""
	}
	return formatSideConversationReferenceMessages(page.Messages)
}

func formatSideConversationReferenceMessages(descMessages []SessionMessage) string {
	var lines []string
	totalRunes := 0
	for i := len(descMessages) - 1; i >= 0; i-- {
		msg := descMessages[i]
		role := strings.ToLower(strings.TrimSpace(msg.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		text := extractSideReferenceMessageText(msg.Payload)
		if text == "" {
			continue
		}
		text = truncateRunes(text, sideReferencePerMessageMaxRune)
		label := "User"
		if role == "assistant" {
			label = "Assistant"
		}
		entry := label + ": " + text
		entryLen := len([]rune(entry))
		if totalRunes+entryLen > sideReferenceTotalMaxRune {
			remaining := sideReferenceTotalMaxRune - totalRunes
			if remaining > 64 {
				lines = append(lines, truncateRunes(entry, remaining))
			}
			break
		}
		lines = append(lines, entry)
		totalRunes += entryLen + 1
	}
	return strings.Join(lines, "\n\n")
}

func extractSideReferenceMessageText(payload map[string]any) string {
	if len(payload) == 0 {
		return ""
	}
	if text, ok := payload["text"].(string); ok {
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			return trimmed
		}
	}
	if blocks, ok := payload["content"].([]any); ok {
		var parts []string
		for _, raw := range blocks {
			block, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if text, ok := block["text"].(string); ok {
				if trimmed := strings.TrimSpace(text); trimmed != "" {
					parts = append(parts, trimmed)
				}
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return ""
}

func truncateRunes(text string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return string(runes[:maxRunes]) + "..."
}
