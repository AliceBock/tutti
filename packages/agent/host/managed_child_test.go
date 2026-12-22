package agenthost_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	host "github.com/tutti-os/tutti/packages/agent/host"
	"github.com/tutti-os/tutti/packages/agent/host/conformance"
	store "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

type childRuntime struct {
	*createGoalRestartRuntime
	db    *store.Store
	calls []host.RuntimeCancelInput
	execs int
}

func (r *childRuntime) Start(ctx context.Context, in host.RuntimeStartInput) (host.RuntimeStartResult, error) {
	out, err := r.createGoalRestartRuntime.Start(ctx, in)
	r.session.Settings = &host.ComposerSettings{Model: "sol", ReasoningEffort: "high"}
	out.Session = r.session
	return out, err
}

func (r *childRuntime) ValidatePromptContent(context.Context, host.RuntimeExecInput) error {
	return nil
}

func (r *childRuntime) Close(context.Context, host.RuntimeCloseInput) error { return nil }

func (r *childRuntime) Exec(ctx context.Context, in host.RuntimeExecInput) (host.RuntimeExecResult, error) {
	r.execs++
	_, err := r.db.ReportActivityState(ctx, store.ActivityStateReport{
		Session: store.SessionStateReport{WorkspaceID: "ws", AgentSessionID: in.AgentSessionID, Provider: "codex", OccurredAtUnixMS: 5},
		Turn:    &store.TurnTransition{WorkspaceID: "ws", AgentSessionID: in.AgentSessionID, TurnID: in.TurnID, Phase: store.TurnPhaseRunning, OccurredAtUnixMS: 5}})
	return host.RuntimeExecResult{TurnID: in.TurnID, Accepted: true}, err
}

func (r *childRuntime) Cancel(_ context.Context, in host.RuntimeCancelInput) (host.RuntimeCancelResult, error) {
	r.calls = append(r.calls, in)
	return host.RuntimeCancelResult{Canceled: true, ConfirmedTargets: in.Targets}, nil
}

func (r *childRuntime) RuntimeSessionLive(_, id string) bool {
	return id == "planner" || id == r.session.ID
}

func TestManagedChild(t *testing.T) {
	for _, mode := range []string{"cancel", "completion", "cancel-child"} {
		t.Run(mode, func(t *testing.T) { testManagedChild(t, mode) })
	}
}

func testManagedChild(t *testing.T, mode string) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "delegation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	s := store.New(db, store.Options{})
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = s.ReportActivityState(ctx, store.ActivityStateReport{
		Session: store.SessionStateReport{WorkspaceID: "ws", AgentSessionID: "planner", Provider: "claude-code", OccurredAtUnixMS: 1},
		Turn:    &store.TurnTransition{WorkspaceID: "ws", AgentSessionID: "planner", TurnID: "plan-turn", Phase: store.TurnPhaseRunning, OccurredAtUnixMS: 2}})
	if err != nil {
		t.Fatal(err)
	}
	rt := &childRuntime{createGoalRestartRuntime: &createGoalRestartRuntime{}, db: s}
	h := host.New(host.Config{CanonicalStore: &host.SQLiteWorkspaceStore{StoreForWorkspace: func(string) *store.Store { return s }}, Runtime: rt, RuntimeOperations: s})
	model, effort := "sol", "high"
	in := host.CreateSessionInput{AgentSessionID: "runner", AgentTargetID: "local:codex", Provider: "codex", Model: &model, ReasoningEffort: &effort,
		TurnID: "work", InitialContent: []host.PromptContentBlock{{Type: "text", Text: "implement"}},
		Delegation: &host.ChildDelegation{ParentSessionID: "planner", ParentTurnID: "stale", Role: "execute", Model: model, ReasoningEffort: effort}}
	if _, err = h.CreateSession(ctx, "ws", in); err == nil || rt.startCount() != 0 {
		t.Fatal("stale delegation reached provider")
	}
	in.Delegation.ParentTurnID = "plan-turn"
	in.Delegation.Model = "unavailable"
	if _, err = h.CreateSession(ctx, "ws", in); err == nil || rt.execs != 0 {
		t.Fatal("model mismatch reached execution")
	}
	in.Delegation.Model = model
	in.Delegation.ReasoningEffort = "low"
	if _, err = h.CreateSession(ctx, "ws", in); err == nil || rt.execs != 0 {
		t.Fatal("effort mismatch reached execution")
	}
	in.Delegation.ReasoningEffort = effort
	if err := conformance.RunManagedChild(ctx, h, in); err != nil {
		t.Fatal(err)
	}
	children, err := s.ListChildSessions(ctx, "ws", "planner")
	if err != nil || len(children) != 1 || children[0].ActiveTurnID != "work" {
		t.Fatalf("children=%#v err=%v", children, err)
	}
	if mode == "cancel-child" {
		if _, err = h.CancelTurn(ctx, host.CancelTurnInput{WorkspaceID: "ws", AgentSessionID: "runner", TurnID: "work", RequireLive: true}); err != nil {
			t.Fatal(err)
		}
		parent, _, err := s.GetTurn(ctx, "ws", "planner", "plan-turn")
		if err != nil || parent.Phase != store.TurnPhaseRunning || len(rt.calls) != 1 || rt.calls[0].RootAgentSessionID != "runner" {
			t.Fatalf("cancel child affected parent: %s %#v %v", parent.Phase, rt.calls, err)
		}
		return
	}
	if mode == "completion" {
		roots, _, err := s.ListSessions(ctx, "ws")
		if err != nil || len(roots) != 1 || roots[0].ID != "planner" {
			t.Fatalf("top-level sessions=%#v err=%v", roots, err)
		}
		for _, id := range []string{"planner", "runner"} {
			turn, provider := "plan-turn", "claude-code"
			if id == "runner" {
				turn, provider = "work", "codex"
			}
			_, err = s.ReportActivityState(ctx, store.ActivityStateReport{
				Session:          store.SessionStateReport{WorkspaceID: "ws", AgentSessionID: id, Provider: provider, OccurredAtUnixMS: 20},
				RootProviderTurn: &store.RootProviderTurnTransition{WorkspaceID: "ws", RootAgentSessionID: id, RootTurnID: turn, ProviderTurnID: "provider-" + turn, Phase: store.RootProviderTurnPhaseCompleted, OccurredAtUnixMS: 20}})
			if err != nil {
				t.Fatalf("complete %s: %v", id, err)
			}
			parent, _, err := s.GetTurn(ctx, "ws", "planner", "plan-turn")
			if err != nil || (parent.Phase == store.TurnPhaseSettled) != (id == "runner") {
				t.Fatalf("parent phase after %s: %v %v", id, parent.Phase, err)
			}
		}
		return
	}
	if _, err = h.CancelTurn(ctx, host.CancelTurnInput{WorkspaceID: "ws", AgentSessionID: "planner", TurnID: "plan-turn", RequireLive: true}); err != nil {
		t.Fatal(err)
	}
	if len(rt.calls) != 2 || rt.calls[0].RootAgentSessionID != "runner" || rt.calls[0].Targets[0].TurnID != "work" || rt.calls[1].RootAgentSessionID != "planner" || len(rt.calls[1].Targets) != 1 {
		t.Fatalf("wrong runtimes: %#v", rt.calls)
	}
}
