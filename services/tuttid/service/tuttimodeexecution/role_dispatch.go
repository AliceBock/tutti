package tuttimodeexecution

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

// RoleAssignmentResolver reads one configured Orchestrator role binding.
type RoleAssignmentResolver interface {
	ResolveRoleAssignment(
		context.Context, string, string,
	) (orchestratorprofilebiz.Assignment, bool, error)
}

type RoleTargetValidator interface {
	ValidateRoleTarget(context.Context, string) error
}

// RoleWakePreparer queues a main wake after a delegated role settles.
type RoleWakePreparer interface {
	PrepareTuttiModeRoleSettledWake(
		context.Context, string, string, time.Time,
	) error
}

// RoleDispatchStore is the durable delegated-role seam.
type RoleDispatchStore interface {
	AdmitTuttiModeRoleDispatch(
		context.Context, executionbiz.RoleDispatchAdmission,
	) (executionbiz.RoleDispatch, error)
	MarkTuttiModeRoleDispatchDispatched(
		context.Context, string, string, string, string,
		time.Time,
	) error
	MarkTuttiModeRoleDispatchSettled(
		context.Context, string, string, string, time.Time,
	) (executionbiz.RoleDispatch, bool, error)
	FailTuttiModeRoleDispatch(
		context.Context, string, string, string, time.Time,
	) error
	GetTuttiModeRoleDispatch(
		context.Context, string, string,
	) (executionbiz.RoleDispatch, error)
	ListPreparedTuttiModeRoleDispatches(
		context.Context, string,
	) ([]executionbiz.RoleDispatch, error)
}

func (service Service) roleDispatchStore() RoleDispatchStore {
	if service.RoleDispatches != nil {
		return service.RoleDispatches
	}
	if store, ok := service.Store.(RoleDispatchStore); ok {
		return store
	}
	return nil
}

// loopDispatchOutcome is the durable result of attempting one role dispatch.
type loopDispatchOutcome struct {
	DispatchID string
	Status     string
	Err        error
}

func (service Service) dispatchLoopRole(
	ctx context.Context,
	decision executionbiz.LoopDecision,
	requestID string,
	round int,
	override orchestratorprofilebiz.Assignment,
	fence loopDecisionFence,
) loopDispatchOutcome {
	if !decision.AdvancesRound() {
		return loopDispatchOutcome{Status: "none"}
	}
	store := service.roleDispatchStore()
	target := service.RoleDispatchTargets
	if store == nil || target == nil {
		return loopDispatchOutcome{Status: "disabled"}
	}
	role := orchestratorprofilebiz.RoleRepairPlanner
	if decision == executionbiz.LoopDecisionArchitectureThenRepair {
		role = orchestratorprofilebiz.RoleArchitectureAdvisor
	}
	return service.dispatchRole(ctx, store, target, role, decision, requestID,
		round, override, fence, "")
}

func (service Service) dispatchRole(
	ctx context.Context,
	store RoleDispatchStore,
	target executionbiz.RoleDispatchTarget,
	role orchestratorprofilebiz.Role,
	decision executionbiz.LoopDecision,
	requestID string,
	round int,
	override orchestratorprofilebiz.Assignment,
	fence loopDecisionFence,
	architectureSessionID string,
) loopDispatchOutcome {
	assignment, assigned := override, override.Assigned()
	var err error
	if !assigned {
		assignment, assigned, err = service.resolveRoleAssignment(ctx, fence.WorkspaceID, role)
	}
	if err != nil {
		return loopDispatchOutcome{Status: "failed", Err: err}
	}
	if !assigned && role == orchestratorprofilebiz.RoleRepairPlanner {
		role = orchestratorprofilebiz.RoleExecutor
		assignment, assigned, err = service.resolveRoleAssignment(
			ctx, fence.WorkspaceID, role,
		)
		if err != nil {
			return loopDispatchOutcome{Status: "failed", Err: err}
		}
	}
	if !assigned {
		return loopDispatchOutcome{Status: "skipped_no_role"}
	}
	dispatchID := executionbiz.RoleDispatchID(
		fence.ExecutionID, round, string(role), requestID,
	)
	sessionID := executionbiz.RoleDispatchSessionID(dispatchID)
	clientSubmitID := executionbiz.RoleDispatchClientSubmitID(dispatchID)
	reviewSummary := service.latestReviewSummary(ctx, fence.WorkspaceID, fence.IssueID)
	executionMode := ""
	if settings, settingsErr := service.resolveLoopSettings(ctx, fence.WorkspaceID); settingsErr == nil {
		executionMode = settings.ExecutionMode
	}
	cwd := service.reviewWorktreePath(ctx, fence)
	prompt := executionbiz.RoleRepairPrompt(executionbiz.RoleRepairPromptInput{
		IssueID:               fence.IssueID,
		CheckpointID:          fence.CheckpointID,
		GraphRevision:         fence.GraphRevision,
		Round:                 round,
		ReviewSummary:         reviewSummary,
		ArchitectureSessionID: architectureSessionID,
		ExecutionMode:         executionMode,
	})
	readOnly := false
	if role == orchestratorprofilebiz.RoleArchitectureAdvisor {
		prompt = executionbiz.RoleArchitecturePrompt(executionbiz.RoleArchitecturePromptInput{
			IssueID:       fence.IssueID,
			CheckpointID:  fence.CheckpointID,
			GraphRevision: fence.GraphRevision,
			ReviewSummary: reviewSummary,
		})
		readOnly = true
	}
	dispatch, err := store.AdmitTuttiModeRoleDispatch(
		ctx,
		executionbiz.RoleDispatchAdmission{
			DispatchID:            dispatchID,
			WorkspaceID:           fence.WorkspaceID,
			ExecutionID:           fence.ExecutionID,
			IssueID:               fence.IssueID,
			CheckpointID:          fence.CheckpointID,
			GraphRevision:         fence.GraphRevision,
			Round:                 round,
			Role:                  string(role),
			Decision:              decision,
			ArchitectureSessionID: architectureSessionID,
			AgentTargetID:         assignment.AgentTargetID,
			Model:                 assignment.Model,
			ReasoningEffort:       assignment.ReasoningEffort,
			SessionID:             sessionID,
			ClientSubmitID:        clientSubmitID,
			Now:                   service.now(),
		},
	)
	if err != nil {
		return loopDispatchOutcome{Status: "failed", Err: err}
	}
	if dispatch.Status != executionbiz.RoleDispatchPrepared {
		return loopDispatchOutcome{DispatchID: dispatch.ID, Status: string(dispatch.Status)}
	}
	// An idempotent admission may return a previously prepared row.
	// Never launch a new provider configuration under its submit identity.
	if dispatch.AgentTargetID != assignment.AgentTargetID || dispatch.Model != assignment.Model ||
		dispatch.ReasoningEffort != assignment.ReasoningEffort {
		return loopDispatchOutcome{DispatchID: dispatch.ID, Status: "failed", Err: executionbiz.ErrRoleDispatchRejected}
	}
	delivery, execErr := target.ExecuteRole(ctx, executionbiz.RoleLaunch{
		WorkspaceID:           fence.WorkspaceID,
		IssueID:               fence.IssueID,
		ExecutionID:           fence.ExecutionID,
		DispatchID:            dispatch.ID,
		Role:                  string(role),
		Decision:              decision,
		Round:                 round,
		AgentTargetID:         assignment.AgentTargetID,
		Model:                 assignment.Model,
		ReasoningEffort:       assignment.ReasoningEffort,
		PermissionModeID:      assignment.PermissionModeID,
		SessionID:             sessionID,
		ClientSubmitID:        clientSubmitID,
		Prompt:                prompt,
		ReadOnly:              readOnly,
		Cwd:                   cwd,
		ArchitectureSessionID: architectureSessionID,
	})
	if execErr != nil {
		_ = store.FailTuttiModeRoleDispatch(
			ctx, fence.WorkspaceID, dispatch.ID, execErr.Error(), service.now(),
		)
		return loopDispatchOutcome{DispatchID: dispatch.ID, Status: "failed", Err: execErr}
	}
	if err := store.MarkTuttiModeRoleDispatchDispatched(
		ctx, fence.WorkspaceID, dispatch.ID,
		delivery.CanonicalSessionID, delivery.CanonicalTurnID, service.now(),
	); err != nil {
		return loopDispatchOutcome{DispatchID: dispatch.ID, Status: "failed", Err: err}
	}
	return loopDispatchOutcome{DispatchID: dispatch.ID, Status: "dispatched"}
}

// RecoverRoleDispatches dispatches prepared role rows exactly once. Agent Host
// dedupes by the deterministic client submit identity, so a recovered dispatch
// never starts a second session.
func (service Service) RecoverRoleDispatches(
	ctx context.Context,
	workspaceID string,
) error {
	store := service.roleDispatchStore()
	target := service.RoleDispatchTargets
	if store == nil || target == nil {
		return nil
	}
	dispatches, err := store.ListPreparedTuttiModeRoleDispatches(
		ctx, strings.TrimSpace(workspaceID),
	)
	if err != nil {
		return err
	}
	var recoveryErrors []error
	for _, dispatch := range dispatches {
		if err := service.redispatchRole(ctx, store, target, dispatch); err != nil {
			recoveryErrors = append(recoveryErrors, err)
		}
	}
	return errors.Join(recoveryErrors...)
}

func (service Service) redispatchRole(
	ctx context.Context,
	store RoleDispatchStore,
	target executionbiz.RoleDispatchTarget,
	dispatch executionbiz.RoleDispatch,
) error {
	if reconciled, err := service.reconcileRoleDispatch(ctx, store, target, dispatch); reconciled {
		return err
	}
	role := orchestratorprofilebiz.Role(dispatch.Role)
	reviewSummary := service.latestReviewSummary(
		ctx, dispatch.WorkspaceID, dispatch.IssueID,
	)
	executionMode := ""
	if settings, settingsErr := service.resolveLoopSettings(ctx, dispatch.WorkspaceID); settingsErr == nil {
		executionMode = settings.ExecutionMode
	}
	cwd := ""
	if service.ReviewContext != nil {
		if binding, bindingErr := service.ReviewContext.ResolveReviewTarget(
			ctx, dispatch.WorkspaceID, dispatch.IssueID,
		); bindingErr == nil {
			cwd = strings.TrimSpace(binding.WorktreePath)
		}
	}
	prompt := executionbiz.RoleRepairPrompt(executionbiz.RoleRepairPromptInput{
		IssueID:               dispatch.IssueID,
		CheckpointID:          dispatch.CheckpointID,
		GraphRevision:         dispatch.GraphRevision,
		Round:                 dispatch.Round,
		ReviewSummary:         reviewSummary,
		ArchitectureSessionID: dispatch.ArchitectureSessionID,
		ExecutionMode:         executionMode,
	})
	readOnly := false
	if role == orchestratorprofilebiz.RoleArchitectureAdvisor {
		prompt = executionbiz.RoleArchitecturePrompt(executionbiz.RoleArchitecturePromptInput{
			IssueID:       dispatch.IssueID,
			CheckpointID:  dispatch.CheckpointID,
			GraphRevision: dispatch.GraphRevision,
			ReviewSummary: reviewSummary,
		})
		readOnly = true
	}
	delivery, err := target.ExecuteRole(ctx, executionbiz.RoleLaunch{
		WorkspaceID:           dispatch.WorkspaceID,
		IssueID:               dispatch.IssueID,
		ExecutionID:           dispatch.ExecutionID,
		DispatchID:            dispatch.ID,
		Role:                  dispatch.Role,
		Decision:              dispatch.Decision,
		Round:                 dispatch.Round,
		AgentTargetID:         dispatch.AgentTargetID,
		Model:                 dispatch.Model,
		ReasoningEffort:       dispatch.ReasoningEffort,
		SessionID:             dispatch.SessionID,
		ClientSubmitID:        dispatch.ClientSubmitID,
		Prompt:                prompt,
		ReadOnly:              readOnly,
		Cwd:                   cwd,
		ArchitectureSessionID: dispatch.ArchitectureSessionID,
	})
	if err != nil {
		reconciled, observeErr := service.reconcileRoleDispatch(ctx, store, target, dispatch)
		if reconciled {
			return observeErr
		}
		if observeErr != nil {
			// An uncertain observation cannot establish that launch failed.
			return errors.Join(err, observeErr)
		}
		return errors.Join(err, store.FailTuttiModeRoleDispatch(
			ctx, dispatch.WorkspaceID, dispatch.ID, err.Error(), service.now(),
		))
	}
	return store.MarkTuttiModeRoleDispatchDispatched(
		ctx, dispatch.WorkspaceID, dispatch.ID,
		delivery.CanonicalSessionID, delivery.CanonicalTurnID, service.now(),
	)
}

func (service Service) reconcileRoleDispatch(
	ctx context.Context,
	store RoleDispatchStore,
	target executionbiz.RoleDispatchTarget,
	dispatch executionbiz.RoleDispatch,
) (bool, error) {
	observation, err := target.ObserveRoleSession(ctx, dispatch.WorkspaceID, dispatch.SessionID)
	if err != nil || !observation.Found || observation.TurnID == "" {
		return false, err
	}
	if err := store.MarkTuttiModeRoleDispatchDispatched(
		ctx, dispatch.WorkspaceID, dispatch.ID, dispatch.SessionID, observation.TurnID, service.now(),
	); err != nil {
		return true, err
	}
	if observation.Settled {
		return true, service.SettleRoleDispatch(ctx, dispatch.WorkspaceID, dispatch.SessionID, observation.TurnID)
	}
	return true, nil
}

// SettleRoleDispatch finalizes a delegated turn and chains architecture into
// repair when the decision asked for decomposition first.
func (service Service) SettleRoleDispatch(
	ctx context.Context,
	workspaceID string,
	sessionID string,
	turnID string,
) error {
	store := service.roleDispatchStore()
	if store == nil {
		return nil
	}
	dispatch, changed, err := store.MarkTuttiModeRoleDispatchSettled(
		ctx,
		strings.TrimSpace(workspaceID),
		strings.TrimSpace(sessionID),
		strings.TrimSpace(turnID),
		service.now(),
	)
	if err != nil || !changed {
		return err
	}
	if dispatch.Role != string(orchestratorprofilebiz.RoleArchitectureAdvisor) ||
		dispatch.Decision != executionbiz.LoopDecisionArchitectureThenRepair {
		return service.prepareRoleSettledWake(ctx, dispatch)
	}
	if service.RoleDispatchTargets == nil {
		return service.prepareRoleSettledWake(ctx, dispatch)
	}
	fence := loopDecisionFence{
		WorkspaceID:   dispatch.WorkspaceID,
		ExecutionID:   dispatch.ExecutionID,
		IssueID:       dispatch.IssueID,
		CheckpointID:  dispatch.CheckpointID,
		GraphRevision: dispatch.GraphRevision,
	}
	outcome := service.dispatchRole(
		ctx, store, service.RoleDispatchTargets,
		orchestratorprofilebiz.RoleRepairPlanner,
		dispatch.Decision,
		"chain-"+dispatch.ID,
		dispatch.Round,
		orchestratorprofilebiz.Assignment{},
		fence,
		dispatch.SessionID,
	)
	if outcome.Err != nil {
		return fmt.Errorf("chain architecture into repair: %w", outcome.Err)
	}
	if outcome.Status != "dispatched" {
		return service.prepareRoleSettledWake(ctx, dispatch)
	}
	return nil
}

func (service Service) prepareRoleSettledWake(
	ctx context.Context,
	dispatch executionbiz.RoleDispatch,
) error {
	if service.RoleWakes == nil {
		return nil
	}
	return service.RoleWakes.PrepareTuttiModeRoleSettledWake(
		ctx, dispatch.WorkspaceID, dispatch.IssueID, service.now(),
	)
}

func (service Service) resolveRoleAssignment(
	ctx context.Context,
	workspaceID string,
	role orchestratorprofilebiz.Role,
) (orchestratorprofilebiz.Assignment, bool, error) {
	if service.RoleAssignments == nil {
		return orchestratorprofilebiz.Assignment{}, false, nil
	}
	return service.RoleAssignments.ResolveRoleAssignment(ctx, workspaceID, string(role))
}

func (service Service) latestReviewSummary(
	ctx context.Context,
	workspaceID string,
	issueID string,
) string {
	store := service.reviewStore()
	if store == nil {
		return ""
	}
	reviews, err := store.ListTuttiModeGoalReviews(ctx, workspaceID, issueID)
	if err != nil {
		return ""
	}
	for index := len(reviews) - 1; index >= 0; index-- {
		review := reviews[index]
		if review.Status == executionbiz.GoalReviewStatusSubmitted &&
			strings.TrimSpace(review.Summary) != "" {
			return review.Summary
		}
	}
	return ""
}

func (service Service) reviewWorktreePath(
	ctx context.Context,
	fence loopDecisionFence,
) string {
	if service.ReviewContext == nil {
		return ""
	}
	binding, err := service.ReviewContext.ResolveReviewTarget(
		ctx, fence.WorkspaceID, fence.IssueID,
	)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(binding.WorktreePath)
}

// loopDecisionFence identifies the execution checkpoint a dispatch belongs to.
type loopDecisionFence struct {
	WorkspaceID   string
	ExecutionID   string
	IssueID       string
	CheckpointID  string
	GraphRevision int64
}
