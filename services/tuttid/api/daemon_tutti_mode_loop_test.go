package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

type stubTuttiModeLoopService struct {
	state     executionbiz.LoopState
	found     bool
	getErr    error
	input     tuttimodeexecutionservice.LoopDecisionInput
	result    tuttimodeexecutionservice.LoopDecisionResult
	decideErr error
}

func (stub *stubTuttiModeLoopService) GetLoopState(
	context.Context, string, string,
) (executionbiz.LoopState, bool, error) {
	return stub.state, stub.found, stub.getErr
}

func (stub *stubTuttiModeLoopService) DecideLoop(
	_ context.Context,
	input tuttimodeexecutionservice.LoopDecisionInput,
) (tuttimodeexecutionservice.LoopDecisionResult, error) {
	stub.input = input
	return stub.result, stub.decideErr
}

func TestGetTuttiModeLoopStateProjectsDurableState(t *testing.T) {
	api := DaemonAPI{TuttiModeLoopService: &stubTuttiModeLoopService{
		found: true,
		state: executionbiz.LoopState{
			CurrentRound: 1, MaxRounds: 3, ExecutionMode: "multi_agent",
			GateMode:     "auto_until_decision_or_cap",
			LastVerdict:  executionbiz.GoalReviewVerdictMoreWork,
			PendingGate:  executionbiz.GateKindReviewVerdict,
			LastDecision: executionbiz.LoopDecisionDirectRepair,
		},
	}}
	response, err := api.GetTuttiModeLoopState(
		context.Background(),
		tuttigenerated.GetTuttiModeLoopStateRequestObject{
			WorkspaceID: "ws-1", IssueID: "issue-1",
		},
	)
	if err != nil {
		t.Fatalf("GetTuttiModeLoopState() error = %v", err)
	}
	ok, isType := response.(tuttigenerated.GetTuttiModeLoopState200JSONResponse)
	if !isType {
		t.Fatalf("response = %T, want 200", response)
	}
	state := tuttigenerated.TuttiModeLoopStateResponse(ok)
	if state.WorkspaceId != "ws-1" || state.IssueId != "issue-1" ||
		state.CurrentRound != 1 || state.MaxRounds != 3 ||
		state.ExecutionMode != "multi_agent" ||
		state.GateMode != "auto_until_decision_or_cap" ||
		state.LastVerdict != "more_work_required" ||
		state.PendingGate != "review_verdict" ||
		state.LastDecision != "direct_repair" {
		t.Fatalf("state = %#v", state)
	}
}

func TestGetTuttiModeLoopStateReportsMissingExecution(t *testing.T) {
	api := DaemonAPI{TuttiModeLoopService: &stubTuttiModeLoopService{}}
	response, err := api.GetTuttiModeLoopState(
		context.Background(),
		tuttigenerated.GetTuttiModeLoopStateRequestObject{
			WorkspaceID: "ws-1", IssueID: "issue-1",
		},
	)
	if err != nil {
		t.Fatalf("GetTuttiModeLoopState() error = %v", err)
	}
	if _, ok := response.(tuttigenerated.GetTuttiModeLoopState404JSONResponse); !ok {
		t.Fatalf("response = %T, want 404", response)
	}
}

func TestDecideTuttiModeLoopMapsTypedDecision(t *testing.T) {
	stub := &stubTuttiModeLoopService{
		result: tuttimodeexecutionservice.LoopDecisionResult{
			ExecutionID: "execution-1", Round: 1, Decision: "architecture_then_repair",
		},
	}
	api := DaemonAPI{TuttiModeLoopService: stub}
	response, err := api.DecideTuttiModeLoop(
		context.Background(),
		tuttigenerated.DecideTuttiModeLoopRequestObject{
			WorkspaceID: "ws-1", IssueID: "issue-1",
			Body: &tuttigenerated.TuttiModeLoopDecisionRequest{
				CheckpointId:          "checkpoint-1",
				ExpectedGraphRevision: 2,
				RequestId:             "decision-1",
				Decision:              "architecture_then_repair",
				RoleTargetOverride: &tuttigenerated.OrchestratorRoleAssignment{
					AgentTargetId: stringPointer("local:antigravity"),
					Model:         stringPointer("gemini-3"),
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("DecideTuttiModeLoop() error = %v", err)
	}
	if stub.input.WorkspaceID != "ws-1" || stub.input.IssueID != "issue-1" ||
		stub.input.CheckpointID != "checkpoint-1" ||
		stub.input.ExpectedGraphRevision != 2 ||
		stub.input.RequestID != "decision-1" ||
		stub.input.Decision != "architecture_then_repair" ||
		stub.input.RoleTargetOverride.AgentTargetID != "local:antigravity" ||
		stub.input.RoleTargetOverride.Model != "gemini-3" ||
		stub.input.ActorID != authenticatedLocalOperatorActorID {
		t.Fatalf("service input = %#v", stub.input)
	}
	ok, isType := response.(tuttigenerated.DecideTuttiModeLoop200JSONResponse)
	if !isType {
		t.Fatalf("response = %T, want 200", response)
	}
	result := tuttigenerated.TuttiModeLoopDecisionResponse(ok)
	if result.ExecutionId != "execution-1" || result.Round != 1 ||
		result.Decision != "architecture_then_repair" {
		t.Fatalf("response = %#v", result)
	}
}

func TestDecideTuttiModeLoopMapsRejectionToConflict(t *testing.T) {
	api := DaemonAPI{TuttiModeLoopService: &stubTuttiModeLoopService{
		decideErr: executionbiz.ErrLoopDecisionRejected,
	}}
	response, err := api.DecideTuttiModeLoop(
		context.Background(),
		tuttigenerated.DecideTuttiModeLoopRequestObject{
			WorkspaceID: "ws-1", IssueID: "issue-1",
			Body: &tuttigenerated.TuttiModeLoopDecisionRequest{
				CheckpointId:          "checkpoint-1",
				ExpectedGraphRevision: 2,
				RequestId:             "decision-1",
				Decision:              "direct_repair",
			},
		},
	)
	if err != nil {
		t.Fatalf("DecideTuttiModeLoop() error = %v", err)
	}
	conflict, ok := response.(tuttigenerated.DecideTuttiModeLoop409JSONResponse)
	if !ok {
		t.Fatalf("response = %T, want 409", response)
	}
	recorder := httptest.NewRecorder()
	if err := conflict.VisitDecideTuttiModeLoopResponse(recorder); err != nil {
		t.Fatalf("visit error = %v", err)
	}
	if recorder.Code != http.StatusConflict {
		t.Fatalf("http status = %d, want 409", recorder.Code)
	}
	var body tuttigenerated.ApiErrorResponse
	decodeGeneratedRouteResponse(t, recorder, &body)
	if body.Error.Code != tuttigenerated.TuttiModeGoalReviewConflict {
		t.Fatalf("error.code = %q", body.Error.Code)
	}
}

func TestDecideTuttiModeLoopRejectsIncompleteBody(t *testing.T) {
	api := DaemonAPI{TuttiModeLoopService: &stubTuttiModeLoopService{}}
	response, err := api.DecideTuttiModeLoop(
		context.Background(),
		tuttigenerated.DecideTuttiModeLoopRequestObject{
			WorkspaceID: "ws-1", IssueID: "issue-1",
			Body: &tuttigenerated.TuttiModeLoopDecisionRequest{},
		},
	)
	if err != nil {
		t.Fatalf("DecideTuttiModeLoop() error = %v", err)
	}
	if _, ok := response.(tuttigenerated.DecideTuttiModeLoop400JSONResponse); !ok {
		t.Fatalf("response = %T, want 400", response)
	}
}

func TestTuttiModeLoopServiceUnavailable(t *testing.T) {
	api := DaemonAPI{}
	get, err := api.GetTuttiModeLoopState(
		context.Background(),
		tuttigenerated.GetTuttiModeLoopStateRequestObject{WorkspaceID: "w", IssueID: "i"},
	)
	if err != nil {
		t.Fatalf("GetTuttiModeLoopState() error = %v", err)
	}
	if _, ok := get.(tuttigenerated.GetTuttiModeLoopState503JSONResponse); !ok {
		t.Fatalf("GET response = %T, want 503", get)
	}
	decide, err := api.DecideTuttiModeLoop(
		context.Background(),
		tuttigenerated.DecideTuttiModeLoopRequestObject{
			WorkspaceID: "w", IssueID: "i",
			Body: &tuttigenerated.TuttiModeLoopDecisionRequest{
				CheckpointId: "c", ExpectedGraphRevision: 1, RequestId: "r",
				Decision: "stop_for_manual",
			},
		},
	)
	if err != nil {
		t.Fatalf("DecideTuttiModeLoop() error = %v", err)
	}
	if _, ok := decide.(tuttigenerated.DecideTuttiModeLoop503JSONResponse); !ok {
		t.Fatalf("POST response = %T, want 503", decide)
	}
}

func TestDecideTuttiModeLoopPropagatesServiceRejection(t *testing.T) {
	want := errors.New("boom")
	api := DaemonAPI{TuttiModeLoopService: &stubTuttiModeLoopService{
		decideErr: want,
	}}
	response, err := api.DecideTuttiModeLoop(
		context.Background(),
		tuttigenerated.DecideTuttiModeLoopRequestObject{
			WorkspaceID: "w", IssueID: "i",
			Body: &tuttigenerated.TuttiModeLoopDecisionRequest{
				CheckpointId: "c", ExpectedGraphRevision: 1, RequestId: "r",
				Decision: "stop_for_manual",
			},
		},
	)
	if err != nil {
		t.Fatalf("DecideTuttiModeLoop() error = %v", err)
	}
	if _, ok := response.(tuttigenerated.DecideTuttiModeLoop502JSONResponse); !ok {
		t.Fatalf("response = %T, want 502", response)
	}
}
