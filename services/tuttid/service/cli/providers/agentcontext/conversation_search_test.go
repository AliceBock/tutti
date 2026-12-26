package agentcontext

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	activity "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
)

type conversationFixture struct {
	activity.ConversationSearchInput
	messages []activity.Message
}

func (*conversationFixture) ListAgentSessionHandoffDestinations(_ context.Context, workspace, id string, self bool) ([]workspacebiz.AgentHandoffDestination, error) {
	if workspace != "ws" || id != "caller" || !self {
		return nil, nil
	}
	return []workspacebiz.AgentHandoffDestination{{SessionID: "peer"}, {SessionID: "caller"}}, nil
}

func (f *conversationFixture) VisitConversationMessages(_ context.Context, in activity.ConversationSearchInput, visit func(activity.Message, string) bool) error {
	f.ConversationSearchInput = in
	for _, m := range f.messages {
		if !visit(m, "reply") {
			break
		}
	}
	return nil
}

func TestSearchCommandReturnsOnlyExactVisibleConversationMatches(t *testing.T) {
	caller := &fakeAgentSessions{getSession: agentservice.Session{ID: "caller", Visible: true, Cwd: "/work", RailSectionKind: activity.RailSectionKindProject, RailProjectPath: "/app", RailSectionKey: "project:/app"}}
	text := strings.Repeat("很长", 300) + "报错.Log%_"
	source := &conversationFixture{}
	for _, tc := range []struct{ role, kind, id, body string }{
		{"assistant", "text", "intermediate", "private 报错.log%_"},
		{"assistant", "tool_call", "tool", "private 报错.log%_"},
		{"user", "text", "prompt", text},
		{"assistant", "text", "reply", "source 报错.LOG%_"},
	} {
		source.messages = append(source.messages, activity.Message{AgentSessionID: "peer", TurnID: "turn", MessageID: tc.id, Role: tc.role, Kind: tc.kind, Status: "completed", Version: 1, Payload: map[string]any{"content": []any{
			map[string]any{"type": "reasoning", "text": "private 报错.log%_"},
			map[string]any{"type": "text", "text": tc.body},
		}}})
	}
	registry, err := cliservice.NewRegistryFromProviders(newTestProvider(fakeWorkspaceCatalog{}, caller).WithConversationSearch(source))
	if err != nil {
		t.Fatal(err)
	}
	registry.AgentSessionCapabilities = standardHandoffCapabilities{}
	request := cliservice.InvokeRequest{CommandID: "agent-context.agent.search", Context: cliservice.InvokeContext{WorkspaceID: "ws", AgentSessionID: "caller"}, Input: map[string]any{"query": "报错.log%_", "scope": "handoff", "limit": 1}}
	result, err := registry.Invoke(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result.Value)
	if err != nil || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "reply") || len(raw) > 1400 {
		t.Fatalf("leaked result %s %v", raw, err)
	}
	items := result.Value["items"].([]any)
	if len(items) != 1 || result.Value["hasMore"] != true {
		t.Fatalf("wrong page %s", raw)
	}
	hit := items[0].(map[string]any)
	if hit["sessionId"] != "peer" || hit["turnId"] != "turn" || hit["messageId"] != "prompt" || hit["author"] != "user" || hit["truncated"] != true || !strings.Contains(hit["snippet"].(string), "报错.Log%_") {
		t.Fatalf("unreadable reference %s", raw)
	}
	if len(source.SessionIDs) != 2 || source.WorkspaceID != "ws" {
		t.Fatalf("scope %#v", source.ConversationSearchInput)
	}
	request.Input = map[string]any{"query": "private", "scope": "project", "author": "assistant", "since": 1, "until": 2}
	result, err = registry.Invoke(t.Context(), request)
	if err != nil || len(result.Value["items"].([]any)) != 0 || source.ProjectSessionID != "caller" || source.Author != "assistant" || source.Since != 1 || source.Until != 2 {
		t.Fatalf("hidden content or wrong project/time filter %#v %v %#v", result, err, source.ConversationSearchInput)
	}
	caller.getSession.RailSectionKind = activity.RailSectionKindConversations
	caller.getSession.RailSectionKey = activity.RailSectionKeyConversations
	caller.getSession.RailProjectPath = ""
	if _, err := registry.Invoke(t.Context(), request); err == nil {
		t.Fatal("Chats cwd granted project search")
	}
	for _, input := range []map[string]any{
		{"query": " "}, {"query": strings.Repeat("界", 129)}, {"query": "a", "scope": "all"}, {"query": "a", "limit": 21}, {"query": "a", "since": 7, "until": 7}, {"query": "a", "workspace-id": "other"},
	} {
		request.Input = input
		if _, err := registry.Invoke(t.Context(), request); err == nil {
			t.Fatalf("accepted invalid input %#v", input)
		}
	}
}
