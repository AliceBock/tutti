package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	agenthost "github.com/tutti-os/tutti/packages/agent/host"
	storesqlite "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/packages/agent/store-sqlite/canonical"
	"github.com/tutti-os/tutti/services/tuttid/api"
	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	workspacebiz "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cli "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/providers/agentcontext"
)

func TestAgentHandoffReferenceHTTPReadsOnlyExactPersistedVisibleMessage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const workspace, session, turn = "handoff-workspace", "source-session", "source-turn"
	store := openIntegrationSQLiteStore(t)
	if err := store.Create(ctx, workspacebiz.Summary{ID: workspace, Name: "Handoff"}); err != nil {
		t.Fatal(err)
	}
	projection := agentservice.NewActivityProjection(store)
	reportTurn := func(id, phase string, at int64) {
		t.Helper()
		state := canonical.WorkspaceAgentTurnStateUpdate{
			TurnID: id, Phase: phase, StartedAtUnixMS: at,
			Origin: storesqlite.TurnOriginUserPrompt,
		}
		if phase == storesqlite.TurnPhaseSettled {
			state.Outcome = storesqlite.TurnOutcomeCompleted
			state.CompletedAtUnixMS = at
		}
		res, err := projection.ReportSessionState(ctx, canonical.ReportSessionStateInput{
			WorkspaceID: workspace, AgentSessionID: session,
			Source: canonical.EventSource{Provider: "codex", ProviderSessionID: "provider-session"},
			State: canonical.WorkspaceAgentSessionStateUpdate{
				Title: "Source", LifecycleStatus: "running", OccurredAtUnixMS: at, Turn: &state,
			},
		})
		if err != nil || !res.Accepted {
			t.Fatalf("report turn: %+v, %v", res, err)
		}
	}
	reportTurn(turn, storesqlite.TurnPhaseSubmitted, 1)
	const userMessageID = "client-submit:user:constraint"
	res, err := projection.ReportSessionMessages(ctx, canonical.ReportSessionMessagesInput{
		WorkspaceID: workspace, AgentSessionID: session,
		Updates: []canonical.WorkspaceAgentSessionMessageUpdate{
			{MessageID: userMessageID, TurnID: turn, Role: "user", Kind: "text", Status: "completed", Payload: map[string]any{"text": "source constraint"}, OccurredAtUnixMS: 2},
			{MessageID: "interim", TurnID: turn, Role: "assistant", Kind: "text", Status: "completed", Payload: map[string]any{"text": "interim output"}, OccurredAtUnixMS: 3},
			{MessageID: "tool", TurnID: turn, Role: "assistant", Kind: "tool_call", Status: "completed", Payload: map[string]any{"text": "tool output"}, OccurredAtUnixMS: 4},
			{MessageID: "final", TurnID: turn, Role: "assistant", Kind: "text", Status: "completed", Payload: map[string]any{"text": "source conclusion"}, OccurredAtUnixMS: 5},
		},
	})
	if err != nil || res.AcceptedCount != 4 {
		t.Fatalf("seed messages: %+v, %v", res, err)
	}
	reportTurn(turn, storesqlite.TurnPhaseSettled, 6)
	reportTurn("another-turn", storesqlite.TurnPhaseSubmitted, 7)

	canonicalStore := &agenthost.SQLiteWorkspaceStore{
		StoreForWorkspace: func(string) *storesqlite.Store { return store.AgentCanonicalStore() },
	}
	host := agenthost.New(agenthost.Config{CanonicalStore: canonicalStore, Runtime: handoffReferenceHostRuntime{}})
	config := agentservice.ServiceConfig{
		Sessions: agentservice.ServiceSessionConfig{
			Reader: projection, MessageReader: projection, TurnStore: store,
		},
	}
	runtime := handoffReferenceServiceRuntime{}
	config.Host = agentservice.ServiceHostConfig{
		ApplicationHost: host, Components: agentservice.NewServiceComponents(runtime, config, canonicalStore),
	}
	sessions := agentservice.NewService(runtime, config)
	t.Run("search and read exact source", func(t *testing.T) {
		registry, err := cli.NewRegistryFromProviders(agentcontext.NewProviderWithLaunchPublisher(handoffWorkspace{store}, sessions, nil).WithConversationSearch(store))
		if err != nil {
			t.Fatal(err)
		}
		request := cli.InvokeRequest{CommandID: "agent-context.agent.search", Context: cli.InvokeContext{WorkspaceID: workspace}, Input: map[string]any{"query": "source"}}
		found, err := registry.Invoke(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		hits := found.Value["items"].([]any)
		if len(hits) != 2 || found.Value["hasMore"] != false {
			t.Fatalf("unexpected matches %#v", found.Value)
		}
		for _, item := range hits {
			hit := item.(map[string]any)
			request.CommandID = "agent-context.agent.get"
			request.Input = map[string]any{"view": "trace", "session-id": hit["sessionId"], "turn-id": hit["turnId"], "message-id": hit["messageId"], "message-author": hit["author"]}
			read, err := registry.Invoke(ctx, request)
			if err != nil || read.Value["message"].(map[string]any)["text"] != hit["snippet"] {
				t.Fatalf("source mismatch %#v / %#v %v", hit, read, err)
			}
		}
	})
	mux := http.NewServeMux()
	api.RegisterRoutes(mux, api.NewRoutes(api.DaemonAPI{
		AgentSessionService: sessions,
	}))

	for _, tc := range []struct {
		name, turnID, messageID, author, body string
	}{
		{"exact user", turn, userMessageID, "user", "source constraint"},
		{"exact assistant", turn, "final", "assistant", "source conclusion"},
		{"wrong author", turn, userMessageID, "assistant", ""},
		{"empty author", turn, userMessageID, "", ""},
		{"invalid author", turn, userMessageID, "system", ""},
		{"wrong turn", "another-turn", userMessageID, "user", ""},
		{"missing message", turn, "missing", "user", ""},
		{"interim assistant", turn, "interim", "assistant", ""},
		{"tool output", turn, "tool", "assistant", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := url.Values{"turnId": {tc.turnID}, "messageId": {tc.messageID}, "messageAuthor": {tc.author}}
			req := httptest.NewRequest(http.MethodGet, "/v1/workspaces/"+workspace+"/agent-sessions/"+session+"/messages?"+query.Encode(), nil)
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, req)
			if tc.body == "" {
				if recorder.Code != http.StatusBadRequest || strings.Contains(recorder.Body.String(), "source constraint") {
					t.Fatalf("unavailable reference returned %d: %s", recorder.Code, recorder.Body.String())
				}
				return
			}
			if recorder.Code != http.StatusOK {
				t.Fatalf("read reference returned %d: %s", recorder.Code, recorder.Body.String())
			}
			var page tuttigenerated.WorkspaceAgentSessionMessagesResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if page.AgentSessionId != session || page.HasMore || len(page.Messages) != 1 {
				t.Fatalf("response must contain exactly one message: %+v", page)
			}
			message := page.Messages[0]
			if message.MessageId != tc.messageID || message.Role != tc.author || message.TurnId == nil ||
				*message.TurnId != tc.turnID || message.Payload == nil || (*message.Payload)["text"] != tc.body {
				t.Fatalf("wrong referenced message: %+v", message)
			}
		})
	}
}

type handoffReferenceHostRuntime struct{ agenthost.RuntimeController }

func (handoffReferenceHostRuntime) Session(string, string) (agenthost.ProviderRuntimeSession, bool) {
	return agenthost.ProviderRuntimeSession{}, false
}

type handoffReferenceServiceRuntime struct{ agentservice.RuntimeController }

func (handoffReferenceServiceRuntime) CanResume(agentservice.RuntimeResumeInput) bool { return false }
