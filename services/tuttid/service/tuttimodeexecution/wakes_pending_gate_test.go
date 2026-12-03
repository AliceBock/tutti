package tuttimodeexecution

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

type pendingGateLoopStore struct {
	state executionbiz.LoopState
	found bool
	err   error
}

func (pendingGateLoopStore) AdmitTuttiModeLoopDecision(
	context.Context, executionbiz.LoopDecisionAdmission,
) (executionbiz.LoopDecisionResult, error) {
	return executionbiz.LoopDecisionResult{}, nil
}

func (store pendingGateLoopStore) GetTuttiModeLoopState(
	context.Context, string, string,
) (executionbiz.LoopState, bool, error) {
	return store.state, store.found, store.err
}

type pendingGateWakeStore struct {
	WakeStore
	wake executionbiz.Wake
}

func (pendingGateWakeStore) DrainTuttiModeSourceActivityInbox(
	context.Context, string,
) error {
	return nil
}

func (store pendingGateWakeStore) GetTuttiModeExecutionWake(
	context.Context, string, string,
) (executionbiz.Wake, bool, error) {
	return store.wake, true, nil
}

func (pendingGateWakeStore) MarkTuttiModeExecutionWakeDispatched(
	context.Context, string, string, string, string, string, time.Time, time.Time,
) error {
	return nil
}

type pendingGateWakeTarget struct {
	sent []string
}

func (*pendingGateWakeTarget) ObserveSourceSession(
	context.Context, string, string,
) (SourceSessionObservation, error) {
	return SourceSessionObservation{Exists: true}, nil
}

func (target *pendingGateWakeTarget) SendMainWake(
	_ context.Context,
	_ string,
	sessionID string,
	_ string,
	prompt string,
) (MainWakeDelivery, error) {
	target.sent = append(target.sent, prompt)
	return MainWakeDelivery{
		CanonicalSessionID: sessionID, CanonicalTurnID: "turn-1",
	}, nil
}

func (*pendingGateWakeTarget) ReadMainWakeTurn(
	context.Context, string, string, string,
) (MainWakeTurnObservation, bool, error) {
	return MainWakeTurnObservation{}, false, nil
}

func projectableMainWake(t *testing.T) executionbiz.Wake {
	t.Helper()
	const issueID = "issue-gate"
	executionID, ok := executionbiz.ExecutionID(issueID)
	if !ok {
		t.Fatal("ExecutionID() rejected the fixture issue")
	}
	const checkpointID = "checkpoint-gate"
	wakeID, ok := executionbiz.MainWakeID(checkpointID, 1)
	if !ok {
		t.Fatal("MainWakeID() rejected the fixture checkpoint")
	}
	clientSubmitID, ok := executionbiz.MainWakeClientSubmitID(wakeID)
	if !ok {
		t.Fatal("MainWakeClientSubmitID() rejected the fixture wake")
	}
	return executionbiz.Wake{
		ID: wakeID, WorkspaceID: "ws-gate", ExecutionID: executionID,
		IssueID: issueID, CheckpointID: checkpointID,
		CheckpointKind:     executionbiz.CheckpointKindAllTasksTerminal,
		CheckpointRevision: 7,
		ReviewMode:         executionbiz.ReviewModeIndependent,
		ReviewID:           "review-gate",
		ReviewStatus:       executionbiz.GoalReviewStatusSubmitted,
		ReviewVerdict:      executionbiz.GoalReviewVerdictMoreWork,
		ReviewSummary:      "The acceptance test still fails.",
		TargetKind:         executionbiz.WakeTargetMain,
		Sequence:           1,
		ClientSubmitID:     clientSubmitID,
		SourceSessionID:    "source-session-1",
		TargetSessionID:    "source-session-1",
		Status:             executionbiz.WakeStatusLeased,
		LeaseOwner:         "lease-owner",
	}
}

func TestDispatchClaimedMainWakeProjectsPendingGate(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	wake := projectableMainWake(t)
	wake.DueAt = now.Add(-time.Minute)
	wake.LeaseExpiresAt = now.Add(time.Hour)
	const capNote = "The loop round cap is reached. Only stop_for_manual is legal."
	cases := []struct {
		name    string
		loops   LoopDecisionStore
		wantCap bool
	}{
		{
			name: "projects the durable cap gate",
			loops: pendingGateLoopStore{
				state: executionbiz.LoopState{
					PendingGate: executionbiz.GateKindCapReached,
				},
				found: true,
			},
			wantCap: true,
		},
		{
			name: "falls back when no state exists",
			loops: pendingGateLoopStore{
				found: false,
			},
		},
		{
			name: "falls back when the state read fails",
			loops: pendingGateLoopStore{
				err: errors.New("loop state unavailable"),
			},
		},
		{
			name: "falls back without a loop store",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			target := &pendingGateWakeTarget{}
			service := Service{
				Wakes:           pendingGateWakeStore{wake: wake},
				MainWakeTargets: target,
				Loops:           test.loops,
				Clock:           func() time.Time { return now },
			}
			if err := service.DispatchClaimedMainWake(
				context.Background(), wake.WorkspaceID, wake.ID, wake.LeaseOwner,
			); err != nil {
				t.Fatalf("DispatchClaimedMainWake() error = %v", err)
			}
			if len(target.sent) != 1 {
				t.Fatalf("delivered prompts = %d, want one", len(target.sent))
			}
			prompt := target.sent[0]
			if got := strings.Contains(prompt, capNote); got != test.wantCap {
				t.Fatalf("cap note present = %v, want %v:\n%s", got, test.wantCap, prompt)
			}
			if !strings.Contains(prompt, "tutti plan issue loop-decision") {
				t.Fatalf("prompt missing the loop-decision command:\n%s", prompt)
			}
		})
	}
}
