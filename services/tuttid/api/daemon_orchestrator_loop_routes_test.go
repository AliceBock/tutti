package api

import (
	"net/http"
	"testing"

	tuttigenerated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

func TestGeneratedOrchestratorRoleProfileRoutes(t *testing.T) {
	profileStub := &stubOrchestratorRoleProfileService{
		profile: orchestratorprofilebiz.Profile{
			WorkspaceID:   "ws-1",
			ExecutionMode: orchestratorprofilebiz.ExecutionModeMultiAgent,
			MaxLoopRounds: 3,
			GateMode:      orchestratorprofilebiz.GateModeAutoUntilDecisionOrCap,
			Roles: map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{
				orchestratorprofilebiz.RoleReviewer: {AgentTargetID: "local:codex"},
			},
		},
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewRoutes(DaemonAPI{
		OrchestratorRoleProfileService: profileStub,
	}))

	recorder := performGeneratedRouteRequest(
		t, mux, http.MethodGet,
		"/v1/workspaces/ws-1/orchestrator-role-profile", nil,
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET status = %d; body: %s", recorder.Code, recorder.Body.String())
	}
	var profile tuttigenerated.OrchestratorRoleProfile
	decodeGeneratedRouteResponse(t, recorder, &profile)
	if profile.WorkspaceId != "ws-1" || profile.MaxLoopRounds != 3 ||
		profile.ExecutionMode != "multi_agent" {
		t.Fatalf("GET profile = %#v", profile)
	}

	recorder = performGeneratedRouteRequest(
		t, mux, http.MethodPut,
		"/v1/workspaces/ws-1/orchestrator-role-profile",
		map[string]any{
			"executionMode": "single_agent",
			"maxLoopRounds": 2,
			"gateMode":      "confirm_each_transition",
			"roles": map[string]any{
				"executor": map[string]any{"agentTargetId": "local:dsh"},
			},
		},
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT status = %d; body: %s", recorder.Code, recorder.Body.String())
	}
	if profileStub.update.ExecutionMode != "single_agent" ||
		profileStub.update.MaxLoopRounds != 2 {
		t.Fatalf("PUT service update = %#v", profileStub.update)
	}
	executor := profileStub.update.Roles[orchestratorprofilebiz.RoleExecutor]
	if executor.AgentTargetID != "local:dsh" {
		t.Fatalf("PUT executor binding = %#v", executor)
	}
}

func TestGeneratedTuttiModeLoopRoutes(t *testing.T) {
	loopStub := &stubTuttiModeLoopService{}
	loopStub.state = executionbiz.LoopState{
		CurrentRound: 1, MaxRounds: 2, ExecutionMode: "multi_agent",
		GateMode: "confirm_each_transition", LastVerdict: "more_work_required",
		PendingGate:  executionbiz.GateKindReviewVerdict,
		CheckpointID: "checkpoint-1", GraphRevision: 4,
	}
	loopStub.found = true
	loopStub.result = tuttimodeexecutionservice.LoopDecisionResult{
		ExecutionID: "execution-1", Round: 2, Decision: "direct_repair",
		DispatchID: "dispatch-1", DispatchStatus: "dispatched",
	}
	loopStub.decideErr = nil
	mux := http.NewServeMux()
	RegisterRoutes(mux, NewRoutes(DaemonAPI{TuttiModeLoopService: loopStub}))

	recorder := performGeneratedRouteRequest(
		t, mux, http.MethodGet,
		"/v1/workspaces/ws-1/issues/issue-1/tutti-mode-loop/state", nil,
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET state status = %d; body: %s", recorder.Code, recorder.Body.String())
	}
	var state tuttigenerated.TuttiModeLoopStateResponse
	decodeGeneratedRouteResponse(t, recorder, &state)
	if state.CheckpointId != "checkpoint-1" || state.GraphRevision != 4 ||
		state.PendingGate != "review_verdict" {
		t.Fatalf("state = %#v", state)
	}

	recorder = performGeneratedRouteRequest(
		t, mux, http.MethodPost,
		"/v1/workspaces/ws-1/issues/issue-1/tutti-mode-loop/decisions",
		map[string]any{
			"checkpointId":          "checkpoint-1",
			"expectedGraphRevision": 4,
			"decision":              "direct_repair",
			"requestId":             "decision-1",
			"roleTargetOverride": map[string]any{
				"agentTargetId": "local:antigravity",
				"model":         "gemini-3",
			},
		},
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST decision status = %d; body: %s", recorder.Code, recorder.Body.String())
	}
	var decision tuttigenerated.TuttiModeLoopDecisionResponse
	decodeGeneratedRouteResponse(t, recorder, &decision)
	if decision.DispatchStatus == nil || *decision.DispatchStatus != "dispatched" ||
		decision.DispatchId == nil || *decision.DispatchId != "dispatch-1" {
		t.Fatalf("decision = %#v", decision)
	}
	if loopStub.input.RoleTargetOverride.AgentTargetID != "local:antigravity" ||
		loopStub.input.RoleTargetOverride.Model != "gemini-3" {
		t.Fatalf("service override = %#v", loopStub.input.RoleTargetOverride)
	}

	loopStub.decideErr = executionbiz.ErrLoopDecisionRejected
	recorder = performGeneratedRouteRequest(
		t, mux, http.MethodPost,
		"/v1/workspaces/ws-1/issues/issue-1/tutti-mode-loop/decisions",
		map[string]any{
			"checkpointId":          "checkpoint-1",
			"expectedGraphRevision": 4,
			"decision":              "direct_repair",
			"requestId":             "decision-2",
		},
	)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("rejected decision status = %d, want 409", recorder.Code)
	}
	var rejection tuttigenerated.ApiErrorResponse
	decodeGeneratedRouteResponse(t, recorder, &rejection)
	if rejection.Error.Code != tuttigenerated.TuttiModeGoalReviewConflict {
		t.Fatalf("rejection code = %q", rejection.Error.Code)
	}
}
