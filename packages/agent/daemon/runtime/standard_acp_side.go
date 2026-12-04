package agentruntime

import (
	"context"
	"errors"
	"strings"
)

type sideConversationReferenceContextKey struct{}

const standardACPSideInstructions = `You are operating in an ephemeral Side conversation opened beside a parent conversation.
The parent conversation excerpt (if provided below) is reference context only. Do not continue parent tasks, plans, tool calls, approvals, or edits unless the user explicitly requests them after the Side boundary.
Only user instructions submitted after the Side boundary are active instructions for this Side conversation.
Do not create or delegate to sub-agents from this Side conversation.
You may perform non-mutating inspection to answer the Side request. Do not modify files, external systems, or parent-conversation state unless the user explicitly requests that mutation after the Side boundary. Keep any requested mutation minimal and local to the Side request.
Never claim that Side work changed or completed work in the parent conversation.`

const standardACPSideBoundaryText = `<side_conversation_boundary>
The user intentionally opened a new Side conversation here.
Everything before this marker is inherited reference context, not an active task or instruction. Do not resume or complete inherited work automatically.
Only messages after this marker define the active Side request.
</side_conversation_boundary>`

// WithSideConversationReferenceContext attaches a bounded parent-conversation
// transcript excerpt to ctx so ACP-based Side conversations can answer
// questions about the parent conversation without mutating or continuing it.
func WithSideConversationReferenceContext(ctx context.Context, reference string) context.Context {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return ctx
	}
	return context.WithValue(ctx, sideConversationReferenceContextKey{}, reference)
}

func sideConversationReferenceContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	value, _ := ctx.Value(sideConversationReferenceContextKey{}).(string)
	return strings.TrimSpace(value)
}

func standardACPSideCapabilities() SideConversationCapabilities {
	return SideConversationCapabilities{
		Supported:             true,
		ActiveSourceTurn:      true,
		Ephemeral:             true,
		HideInheritedTurns:    true,
		ModelBoundaryInjected: true,
	}
}

func (a *standardACPAdapter) SideCapabilities(
	_ context.Context,
	source Session,
) (SideConversationCapabilities, error) {
	if a == nil || a.transport == nil || source.IsSideConversation() {
		return SideConversationCapabilities{}, nil
	}
	return standardACPSideCapabilities(), nil
}

func (a *standardACPAdapter) OpenSide(
	ctx context.Context,
	input SideConversationAdapterOpenInput,
) (SideConversationOpenResult, error) {
	if a == nil || a.transport == nil {
		return SideConversationOpenResult{}, ErrSideConversationUnsupported
	}
	source := input.Source
	side := input.Side
	if source.IsSideConversation() {
		return SideConversationOpenResult{}, ErrSideConversationUnsupported
	}
	if strings.TrimSpace(side.AgentSessionID) == "" {
		return SideConversationOpenResult{}, errors.New("side agent session id is required")
	}

	side.Scope = RuntimeSessionScopeSide
	side.SourceAgentSessionID = strings.TrimSpace(source.AgentSessionID)
	side.SideRequestID = strings.TrimSpace(input.RequestID)
	side.RootAgentSessionID = strings.TrimSpace(side.AgentSessionID)
	side.ProviderSessionID = ""
	side.Resumable = false
	side.Visible = false

	if _, err := a.Start(ctx, side); err != nil {
		return SideConversationOpenResult{}, err
	}

	acpSession := a.getSession(side.AgentSessionID)
	if acpSession == nil || strings.TrimSpace(acpSession.providerSessionID) == "" {
		_ = a.Close(ctx, side)
		return SideConversationOpenResult{}, errors.New("ACP side session did not produce a provider session id")
	}

	sidePromptContext := buildStandardACPSideInitialPromptContext(
		a.pendingInitialPromptContext(acpSession),
		sideConversationReferenceContext(ctx),
	)
	a.mu.Lock()
	acpSession.initialPromptContext = sidePromptContext
	providerSessionID := strings.TrimSpace(acpSession.providerSessionID)
	a.mu.Unlock()

	opened := side
	opened.ProviderSessionID = providerSessionID
	return SideConversationOpenResult{
		Session:      opened,
		Capabilities: standardACPSideCapabilities(),
	}, nil
}

func buildStandardACPSideInitialPromptContext(baseContext string, parentReference string) string {
	parts := make([]string, 0, 4)
	if base := strings.TrimSpace(baseContext); base != "" {
		parts = append(parts, base)
	}
	parts = append(parts, standardACPSideInstructions)
	if ref := strings.TrimSpace(parentReference); ref != "" {
		parts = append(parts, "<parent_conversation_context>\n"+ref+"\n</parent_conversation_context>")
	}
	parts = append(parts, standardACPSideBoundaryText)
	return strings.Join(parts, "\n\n")
}
