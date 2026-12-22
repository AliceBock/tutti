package agent

import (
	"errors"
	"testing"
	"time"
)

func TestPrivateBotSessionRejectsOrdinaryInProcessCalls(t *testing.T) {
	ctx := t.Context()
	const ws, id = "workspace", "bot-private"
	reader := &fakeSessionReader{sessions: map[string]PersistedSession{
		ws + ":" + id: {ID: id, WorkspaceID: ws, Provider: "codex"},
	}}
	service := newIsolatedAgentService(newFakeRuntime())
	service.SessionReader = reader
	for name, act := range map[string]func() error{
		"detail": func() error {
			_, err := service.GetDetailWithProjection(ctx, ws, id, SessionDetailProjectionMessageHydration)
			return err
		},
		"settings": func() error {
			mode := "read-only"
			_, err := service.UpdateSettings(ctx, ws, id, ComposerSettingsPatch{PermissionModeID: &mode})
			return err
		},
		"wait": func() error {
			_, err := service.Wait(ctx, WaitInput{WorkspaceID: ws, AgentSessionID: id, Timeout: time.Millisecond})
			return err
		},
		"cancel": func() error {
			_, err := service.CancelTurn(ctx, ws, id, "turn")
			return err
		},
		"turn": func() error {
			_, _, err := service.GetTurn(ctx, ws, id, "turn")
			return err
		},
		"turn history": func() error {
			_, err := service.ListTurns(ctx, ws, id, ListTurnsInput{Limit: 1})
			return err
		},
		"fork": func() error {
			_, err := service.Fork(ctx, ws, id, ForkSessionInput{TargetAgentSessionID: "fork", RequestID: "request", ThroughTurnID: "turn"})
			return err
		},
		"delete": func() error {
			_, err := service.Delete(ctx, ws, id)
			return err
		},
		"batch delete": func() error {
			_, err := service.DeleteSessionsBatch(ctx, ws, DeleteSessionsBatchInput{SessionIDs: []string{id}})
			return err
		},
		"side conversation": func() error {
			_, err := service.OpenSideConversation(ctx, ws, id, OpenSideConversationInput{SideAgentSessionID: "side", RequestID: "request"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := act(); !errors.Is(err, ErrSessionNotFound) {
				t.Fatalf("private runtime returned %v", err)
			}
		})
	}
	if _, err := service.Get(WithBotSession(ctx, ws, id), ws, id); err != nil {
		t.Fatalf("Bot worker could not query its own session: %v", err)
	}
	if _, err := service.Get(WithBotSession(ctx, "other", id), ws, id); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("admission from another workspace returned %v", err)
	}
}
