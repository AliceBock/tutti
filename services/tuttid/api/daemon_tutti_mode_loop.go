package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	"github.com/tutti-os/tutti/services/tuttid/apierrors"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
	tuttitypes "github.com/tutti-os/tutti/services/tuttid/types"
)

// TuttiModeLoopService owns the durable review-to-repair gate.
type TuttiModeLoopService interface {
	GetLoopState(
		context.Context, string, string,
	) (executionbiz.LoopState, bool, error)
	DecideLoop(
		context.Context, tuttimodeexecutionservice.LoopDecisionInput,
	) (tuttimodeexecutionservice.LoopDecisionResult, error)
}

func registerTuttiModeLoopRoutes(
	mux *http.ServeMux,
	wrapper *tuttigenerated.ServerInterfaceWrapper,
) {
	mux.HandleFunc("/v1/workspaces/{workspaceID}/issues/{issueID}/tutti-mode-loop/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			tuttitypes.WriteMethodNotAllowed(w)
			return
		}
		wrapper.GetTuttiModeLoopState(w, r)
	})
	mux.HandleFunc("/v1/workspaces/{workspaceID}/issues/{issueID}/tutti-mode-loop/decisions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			tuttitypes.WriteMethodNotAllowed(w)
			return
		}
		wrapper.DecideTuttiModeLoop(w, r)
	})
}

func (api DaemonAPI) GetTuttiModeLoopState(
	ctx context.Context,
	request tuttigenerated.GetTuttiModeLoopStateRequestObject,
) (tuttigenerated.GetTuttiModeLoopStateResponseObject, error) {
	if api.TuttiModeLoopService == nil {
		return tuttigenerated.GetTuttiModeLoopState503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				goalReviewProtocolError(
					apierrors.StatusServiceUnavailable,
					tuttigenerated.TuttiModeGoalReviewServiceUnavailable,
					"tutti_goal_review_service_unavailable",
				),
			),
		}, nil
	}
	state, found, err := api.TuttiModeLoopService.GetLoopState(
		ctx,
		strings.TrimSpace(request.WorkspaceID),
		strings.TrimSpace(request.IssueID),
	)
	if err != nil {
		return writeTuttiModeLoopError(err), nil
	}
	if !found {
		return tuttigenerated.GetTuttiModeLoopState404JSONResponse{
			TuttiModeGoalReviewNotFoundErrorJSONResponse: tuttigenerated.TuttiModeGoalReviewNotFoundErrorJSONResponse(
				protocolErrorResponse(goalReviewProtocolError(
					apierrors.StatusWorkspaceNotFound,
					tuttigenerated.TuttiModeGoalReviewNotFound,
					"tutti_goal_review_not_found",
				)),
			),
		}, nil
	}
	return tuttigenerated.GetTuttiModeLoopState200JSONResponse(
		generatedTuttiModeLoopState(request.WorkspaceID, request.IssueID, state),
	), nil
}

func (api DaemonAPI) DecideTuttiModeLoop(
	ctx context.Context,
	request tuttigenerated.DecideTuttiModeLoopRequestObject,
) (tuttigenerated.DecideTuttiModeLoopResponseObject, error) {
	if request.Body == nil {
		return decideTuttiModeLoopInvalidRequest(apierrors.EmptyBody()), nil
	}
	body := request.Body
	if strings.TrimSpace(body.CheckpointId) == "" ||
		body.ExpectedGraphRevision < 1 ||
		strings.TrimSpace(body.RequestId) == "" ||
		strings.TrimSpace(string(body.Decision)) == "" {
		return decideTuttiModeLoopInvalidRequest(
			apierrors.MalformedRequest(apierrors.WithDeveloperMessage(
				"checkpointId, expectedGraphRevision, decision, and requestId are required",
			)),
		), nil
	}
	if api.TuttiModeLoopService == nil {
		return tuttigenerated.DecideTuttiModeLoop503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				goalReviewProtocolError(
					apierrors.StatusServiceUnavailable,
					tuttigenerated.TuttiModeGoalReviewServiceUnavailable,
					"tutti_goal_review_service_unavailable",
				),
			),
		}, nil
	}
	result, err := api.TuttiModeLoopService.DecideLoop(
		ctx,
		tuttimodeexecutionservice.LoopDecisionInput{
			WorkspaceID:           strings.TrimSpace(request.WorkspaceID),
			IssueID:               strings.TrimSpace(request.IssueID),
			CheckpointID:          strings.TrimSpace(body.CheckpointId),
			ExpectedGraphRevision: body.ExpectedGraphRevision,
			RequestID:             strings.TrimSpace(body.RequestId),
			ActorID:               authenticatedLocalOperatorActorID,
			Decision:              string(body.Decision),
			RoleTargetOverride:    orchestratorAssignmentFromGenerated(body.RoleTargetOverride),
		},
	)
	if err != nil {
		return writeDecideTuttiModeLoopError(err), nil
	}
	response := tuttigenerated.DecideTuttiModeLoop200JSONResponse{
		ExecutionId: result.ExecutionID,
		Round:       result.Round,
		Decision:    tuttigenerated.TuttiModeLoopDecisionResponseDecision(result.Decision),
	}
	if result.DispatchID != "" {
		response.DispatchId = stringPointer(result.DispatchID)
	}
	if result.DispatchStatus != "" {
		status := tuttigenerated.TuttiModeLoopDecisionResponseDispatchStatus(result.DispatchStatus)
		response.DispatchStatus = &status
	}
	if result.DispatchError != "" {
		response.DispatchError = stringPointer(result.DispatchError)
	}
	return response, nil
}

func orchestratorAssignmentFromGenerated(
	assignment *tuttigenerated.OrchestratorRoleAssignment,
) orchestratorprofilebiz.Assignment {
	if assignment == nil {
		return orchestratorprofilebiz.Assignment{}
	}
	return orchestratorprofilebiz.Assignment{
		AgentTargetID:   orchestratorTrimmedString(assignment.AgentTargetId),
		Model:           orchestratorTrimmedString(assignment.Model),
		ReasoningEffort: orchestratorTrimmedString(assignment.ReasoningEffort),
	}
}

func generatedTuttiModeLoopState(
	workspaceID string,
	issueID string,
	state executionbiz.LoopState,
) tuttigenerated.TuttiModeLoopStateResponse {
	return tuttigenerated.TuttiModeLoopStateResponse{
		WorkspaceId:   workspaceID,
		IssueId:       issueID,
		CurrentRound:  state.CurrentRound,
		MaxRounds:     state.MaxRounds,
		ExecutionMode: tuttimodegeneratedExecutionMode(state.ExecutionMode),
		GateMode:      tuttimodegeneratedGateMode(state.GateMode),
		LastVerdict:   tuttimodegeneratedVerdict(state.LastVerdict),
		PendingGate:   tuttimodegeneratedPendingGate(state.PendingGate),
		LastDecision:  tuttimodegeneratedLastDecision(state.LastDecision),
		CheckpointId:  state.CheckpointID,
		GraphRevision: state.GraphRevision,
	}
}

func tuttimodegeneratedExecutionMode(value string) tuttigenerated.TuttiModeLoopStateResponseExecutionMode {
	if value == "multi_agent" {
		return tuttigenerated.TuttiModeLoopStateResponseExecutionMode("multi_agent")
	}
	return tuttigenerated.TuttiModeLoopStateResponseExecutionMode("single_agent")
}

func tuttimodegeneratedGateMode(value string) tuttigenerated.TuttiModeLoopStateResponseGateMode {
	if value == "auto_until_decision_or_cap" {
		return tuttigenerated.TuttiModeLoopStateResponseGateMode("auto_until_decision_or_cap")
	}
	return tuttigenerated.TuttiModeLoopStateResponseGateMode("confirm_each_transition")
}

func tuttimodegeneratedVerdict(
	value executionbiz.GoalReviewVerdict,
) tuttigenerated.TuttiModeLoopStateResponseLastVerdict {
	return tuttigenerated.TuttiModeLoopStateResponseLastVerdict(string(value))
}

func tuttimodegeneratedPendingGate(
	value executionbiz.GateKind,
) tuttigenerated.TuttiModeLoopStateResponsePendingGate {
	return tuttigenerated.TuttiModeLoopStateResponsePendingGate(string(value))
}

func tuttimodegeneratedLastDecision(
	value executionbiz.LoopDecision,
) tuttigenerated.TuttiModeLoopStateResponseLastDecision {
	return tuttigenerated.TuttiModeLoopStateResponseLastDecision(string(value))
}

func decideTuttiModeLoopInvalidRequest(
	err *apierrors.ProtocolError,
) tuttigenerated.DecideTuttiModeLoopResponseObject {
	return tuttigenerated.DecideTuttiModeLoop400JSONResponse{
		InvalidRequestErrorJSONResponse: invalidRequestError(err),
	}
}

func writeTuttiModeLoopError(err error) tuttigenerated.GetTuttiModeLoopStateResponseObject {
	switch {
	case errors.Is(err, tuttimodeexecutionservice.ErrExecutionNotFound):
		return tuttigenerated.GetTuttiModeLoopState404JSONResponse{
			TuttiModeGoalReviewNotFoundErrorJSONResponse: tuttigenerated.TuttiModeGoalReviewNotFoundErrorJSONResponse(
				protocolErrorResponse(goalReviewProtocolError(
					apierrors.StatusWorkspaceNotFound,
					tuttigenerated.TuttiModeGoalReviewNotFound,
					"tutti_goal_review_not_found",
				)),
			),
		}
	case errors.Is(err, tuttimodeexecutionservice.ErrServiceUnavailable):
		return tuttigenerated.GetTuttiModeLoopState503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				goalReviewProtocolError(
					apierrors.StatusServiceUnavailable,
					tuttigenerated.TuttiModeGoalReviewServiceUnavailable,
					"tutti_goal_review_service_unavailable",
				),
			),
		}
	default:
		return tuttigenerated.GetTuttiModeLoopState502JSONResponse{
			WorkspaceOperationErrorJSONResponse: workspaceOperationError(
				goalReviewProtocolError(
					apierrors.StatusWorkspaceOperationFailed,
					tuttigenerated.TuttiModeGoalReviewOperationFailed,
					"tutti_goal_review_operation_failed",
				),
			),
		}
	}
}

func writeDecideTuttiModeLoopError(err error) tuttigenerated.DecideTuttiModeLoopResponseObject {
	switch {
	case errors.Is(err, tuttimodeexecutionservice.ErrExecutionNotFound):
		return tuttigenerated.DecideTuttiModeLoop404JSONResponse{
			TuttiModeGoalReviewNotFoundErrorJSONResponse: tuttigenerated.TuttiModeGoalReviewNotFoundErrorJSONResponse(
				protocolErrorResponse(goalReviewProtocolError(
					apierrors.StatusWorkspaceNotFound,
					tuttigenerated.TuttiModeGoalReviewNotFound,
					"tutti_goal_review_not_found",
				)),
			),
		}
	case errors.Is(err, executionbiz.ErrLoopDecisionRejected):
		return tuttigenerated.DecideTuttiModeLoop409JSONResponse{
			TuttiModeGoalReviewConflictErrorJSONResponse: tuttigenerated.TuttiModeGoalReviewConflictErrorJSONResponse(
				protocolErrorResponse(goalReviewProtocolError(
					apierrors.StatusWorkspaceIssueExists,
					tuttigenerated.TuttiModeGoalReviewConflict,
					"tutti_goal_review_conflict",
				)),
			),
		}
	case errors.Is(err, tuttimodeexecutionservice.ErrServiceUnavailable):
		return tuttigenerated.DecideTuttiModeLoop503JSONResponse{
			ServiceUnavailableErrorJSONResponse: serviceUnavailableError(
				goalReviewProtocolError(
					apierrors.StatusServiceUnavailable,
					tuttigenerated.TuttiModeGoalReviewServiceUnavailable,
					"tutti_goal_review_service_unavailable",
				),
			),
		}
	default:
		return tuttigenerated.DecideTuttiModeLoop502JSONResponse{
			WorkspaceOperationErrorJSONResponse: workspaceOperationError(
				goalReviewProtocolError(
					apierrors.StatusWorkspaceOperationFailed,
					tuttigenerated.TuttiModeGoalReviewOperationFailed,
					"tutti_goal_review_operation_failed",
				),
			),
		}
	}
}
