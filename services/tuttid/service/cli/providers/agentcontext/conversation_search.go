package agentcontext

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/framework"
)

type ConversationSearchStore interface {
	VisitConversationMessages(context.Context, agentactivitybiz.ConversationSearchInput, func(agentactivitybiz.Message, string) bool) error
	ListAgentSessionHandoffDestinations(context.Context, string, string, bool) ([]workspacebiz.AgentHandoffDestination, error)
}

func (p Provider) WithConversationSearch(store ConversationSearchStore) Provider {
	p.conversationSearch = store
	return p
}

type conversationSearchInput struct {
	Query  string `cli:"query" validate:"required" description:"Literal text to find (1-128 Unicode characters, case-insensitive)."`
	Scope  string `cli:"scope" enum:"workspace,project,handoff" default:"workspace" description:"Current workspace, invoking session's project section, or its live Handoff group."`
	Author string `cli:"author" enum:"user,assistant" description:"Restrict to one message author."`
	Since  int64  `cli:"since" validate:"min=0" description:"Inclusive lower bound in Unix milliseconds."`
	Until  *int64 `cli:"until" validate:"min=1" description:"Exclusive upper bound in Unix milliseconds."`
	Limit  int    `cli:"limit" validate:"min=1,max=20" default:"5" description:"Maximum hits to return."`
}

func (p Provider) newSearchCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[conversationSearchInput]{
		ID: appID + ".agent.search", Path: []string{"agent", "search"},
		Summary:     "Search visible conversation history",
		Description: "Find literal text in user messages and final assistant replies. Read the original with agent get --view trace using each hit's session, turn, message and author.",
		Kind:        framework.KindGet, Workspace: framework.WorkspaceRequired, Workspaces: p.workspaces,
		Inputs: framework.FromStruct[conversationSearchInput](),
		Output: framework.OutputSpec{DefaultMode: cliservice.OutputModeJSON, DefaultView: framework.ViewDetail, JSON: true,
			JSONViews: map[framework.OutputView]func(any) map[string]any{framework.ViewDetail: func(result any) map[string]any { return result.(map[string]any) }}},
		Run: p.runSearch,
	})
}

func (p Provider) runSearch(ctx context.Context, invoke framework.InvokeContext, in conversationSearchInput) (any, error) {
	for key := range invoke.Request.Input {
		switch key {
		case "query", "scope", "author", "since", "until", "limit":
		default:
			return nil, cliservice.InvalidInputKeyError(key)
		}
	}
	if invoke.WorkspaceID == "" || strings.TrimSpace(invoke.Request.Context.WorkspaceID) != invoke.WorkspaceID {
		return nil, cliservice.InvalidInputReasonError("search_workspace_required", "Run inside a workspace", nil)
	}
	if in.Query == "" || utf8.RuneCountInString(in.Query) > 128 {
		return nil, fmt.Errorf("%w: --query requires 1 to 128 characters", cliservice.ErrInvalidInput)
	}
	filters := agentactivitybiz.ConversationSearchInput{WorkspaceID: invoke.WorkspaceID, Author: in.Author, Since: in.Since, Query: in.Query}
	if in.Until != nil {
		if *in.Until <= in.Since {
			return nil, fmt.Errorf("%w: --until must be greater than --since", cliservice.ErrInvalidInput)
		}
		filters.Until = *in.Until
	}
	if p.conversationSearch == nil || p.sessions == nil {
		return nil, cliservice.ServiceUnavailableError("Conversation search unavailable", nil)
	}
	if err := p.conversationScope(ctx, invoke.Request.Context.AgentSessionID, in.Scope, &filters); err != nil {
		return nil, err
	}

	query := strings.ToLower(in.Query)
	items := make([]any, 0, in.Limit)
	hasMore := false
	err := p.conversationSearch.VisitConversationMessages(ctx, filters, func(m agentactivitybiz.Message, final string) bool {
		message := agentservice.SessionMessage{AgentSessionID: m.AgentSessionID, MessageID: m.MessageID, TurnID: m.TurnID,
			Role: m.Role, Kind: m.Kind, Status: m.Status, Version: m.Version, Semantics: m.Semantics}
		if bot.IsRuntimeSessionID(m.AgentSessionID) || strings.TrimSpace(m.MessageID) == "" || strings.TrimSpace(m.TurnID) == "" ||
			!agentservice.IsHandoffReferenceMessage(message, m.AgentSessionID, m.TurnID, m.MessageID, m.Role, final) {
			return true
		}
		snippet, truncated := conversationSearchSnippet(exactConversationMessageText(m.Payload), query)
		if snippet == "" {
			return true
		}
		if len(items) == in.Limit {
			hasMore = true
			return false
		}
		items = append(items, map[string]any{
			"sessionId": m.AgentSessionID, "turnId": m.TurnID, "messageId": m.MessageID, "author": m.Role,
			"occurredAtUnixMs": m.OccurredAtUnixMS, "snippet": snippet, "truncated": truncated,
		})
		return true
	})
	if err != nil {
		return nil, cliservice.WorkspaceOperationError("Cannot search conversation history", err)
	}
	return map[string]any{"items": items, "hasMore": hasMore, "scope": in.Scope}, nil
}

func (p Provider) conversationScope(ctx context.Context, caller, scope string, filters *agentactivitybiz.ConversationSearchInput) error {
	caller = strings.TrimSpace(caller)
	if caller == "" && scope == "workspace" {
		return nil
	}
	if caller == "" {
		return cliservice.InvalidInputReasonError("search_session_required", "This scope requires an invoking agent session", nil)
	}
	source, err := p.sessions.Get(ctx, filters.WorkspaceID, caller)
	if err != nil || source.ID != caller || !source.Visible {
		return cliservice.InvalidInputReasonError("search_session_unavailable", "Invoking session unavailable", err)
	}
	switch scope {
	case "workspace":
		return nil
	case "project":
		if source.RailSectionKind != agentactivitybiz.RailSectionKindProject ||
			strings.TrimSpace(source.RailProjectPath) == "" ||
			source.RailSectionKey != agentactivitybiz.RailSectionKeyForProject(source.RailProjectPath) {
			return cliservice.InvalidInputReasonError("search_project_required", "Run inside a project session", nil)
		}
		filters.ProjectSessionID = caller
	case "handoff":
		peers, err := p.conversationSearch.ListAgentSessionHandoffDestinations(ctx, filters.WorkspaceID, caller, true)
		if err != nil {
			return cliservice.WorkspaceOperationError("Cannot resolve current Handoff group", err)
		}
		if len(peers) == 0 {
			return cliservice.InvalidInputReasonError("search_handoff_required", "Run inside a Handoff group", nil)
		}
		filters.SessionIDs = make([]string, 0, len(peers))
		for _, peer := range peers {
			filters.SessionIDs = append(filters.SessionIDs, peer.SessionID)
		}
	default:
		return cliservice.InvalidInputKeyError("scope")
	}
	return nil
}

func conversationSearchSnippet(text, query string) (string, bool) {
	const budget = 240
	lower := text
	if strings.ToUpper(query) != query {
		lower = strings.ToLower(text)
	}
	before, _, found := strings.Cut(lower, query)
	if !found {
		return "", false
	}
	runes := []rune(text)
	index := utf8.RuneCountInString(before)
	start := max(0, index-(budget-utf8.RuneCountInString(query))/2)
	end := min(len(runes), start+budget)
	start = max(0, end-budget)
	return string(runes[start:end]), len(runes) > budget
}
