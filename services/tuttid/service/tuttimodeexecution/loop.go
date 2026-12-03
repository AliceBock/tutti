package tuttimodeexecution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

// LoopSettingsResolver reads the live Orchestrator loop controls so each
// verdict applies the current cap, gate mode, and role snapshot.
type LoopSettingsResolver interface {
	ResolveLoopSettings(context.Context, string) (executionbiz.LoopSettings, error)
}

// LoopDecisionStore is the durable goal-loop seam.
type LoopDecisionStore interface {
	AdmitTuttiModeLoopDecision(
		context.Context, executionbiz.LoopDecisionAdmission,
	) (executionbiz.LoopDecisionResult, error)
	GetTuttiModeLoopState(
		context.Context, string, string,
	) (executionbiz.LoopState, bool, error)
}

// LoopDecisionInput is one typed review-to-repair decision.
type LoopDecisionInput struct {
	// SourceSessionID is set by the agent CLI so a foreign session cannot
	// decide another execution loop. Desktop HTTP calls leave it empty.
	SourceSessionID       string
	WorkspaceID           string
	IssueID               string
	CheckpointID          string
	ExpectedGraphRevision int64
	RequestID             string
	ActorID               string
	Decision              string
	// RoleTargetOverride optionally selects the delegated role target for this
	// step only. Empty values inherit the configured profile binding.
	RoleTargetOverride orchestratorprofilebiz.Assignment
}

// LoopDecisionResult is the durable outcome of a gate decision.
type LoopDecisionResult struct {
	ExecutionID    string
	Round          int
	Decision       string
	PendingGate    string
	Replayed       bool
	DispatchID     string
	DispatchStatus string
	DispatchError  string
}

// loopStore resolves the durable loop seam, preferring the explicit field.
func (service Service) loopStore() LoopDecisionStore {
	if service.Loops != nil {
		return service.Loops
	}
	if store, ok := service.Store.(LoopDecisionStore); ok {
		return store
	}
	return nil
}

// GetLoopState exposes the durable loop projection for one Issue.
func (service Service) GetLoopState(
	ctx context.Context,
	workspaceID string,
	issueID string,
) (executionbiz.LoopState, bool, error) {
	store := service.loopStore()
	if store == nil {
		return executionbiz.LoopState{}, false, ErrServiceUnavailable
	}
	return store.GetTuttiModeLoopState(
		ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(issueID),
	)
}

// DecideLoop records the user's explicit gate choice. The daemon never advances
// a repair round without it, and an exhausted cap only accepts stop_for_manual.
func (service Service) DecideLoop(
	ctx context.Context,
	input LoopDecisionInput,
) (LoopDecisionResult, error) {
	store := service.loopStore()
	input.WorkspaceID = strings.TrimSpace(input.WorkspaceID)
	input.IssueID = strings.TrimSpace(input.IssueID)
	input.CheckpointID = strings.TrimSpace(input.CheckpointID)
	input.RequestID = strings.TrimSpace(input.RequestID)
	input.ActorID = strings.TrimSpace(input.ActorID)
	decision, valid := executionbiz.NormalizeLoopDecision(input.Decision)
	if !valid {
		return LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if store == nil {
		return LoopDecisionResult{}, ErrServiceUnavailable
	}
	if input.WorkspaceID == "" || input.IssueID == "" ||
		input.CheckpointID == "" || input.RequestID == "" ||
		input.ExpectedGraphRevision < 1 {
		return LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if input.ActorID == "" {
		input.ActorID = "desktop"
	}
	override := input.RoleTargetOverride
	override.AgentTargetID = strings.TrimSpace(override.AgentTargetID)
	override.Model = strings.TrimSpace(override.Model)
	override.ReasoningEffort = strings.TrimSpace(override.ReasoningEffort)
	if (override.Model != "" || override.ReasoningEffort != "") &&
		override.AgentTargetID == "" {
		return LoopDecisionResult{}, executionbiz.ErrLoopDecisionRejected
	}
	if override.AgentTargetID != "" && service.RoleTargets != nil {
		if err := service.RoleTargets.ValidateRoleTarget(ctx, override.AgentTargetID); err != nil {
			return LoopDecisionResult{}, fmt.Errorf("%w: %v", executionbiz.ErrLoopDecisionRejected, err)
		}
	}
	input.RoleTargetOverride = override
	digest, err := loopDecisionDigest(input, decision)
	if err != nil {
		return LoopDecisionResult{}, err
	}
	result, err := store.AdmitTuttiModeLoopDecision(
		ctx,
		executionbiz.LoopDecisionAdmission{
			SourceSessionID:       input.SourceSessionID,
			WorkspaceID:           input.WorkspaceID,
			IssueID:               input.IssueID,
			CheckpointID:          input.CheckpointID,
			ExpectedGraphRevision: input.ExpectedGraphRevision,
			RequestID:             input.RequestID,
			InputSHA256:           digest,
			ActorID:               input.ActorID,
			Decision:              decision,
			Now:                   service.now(),
			BeforeStep:            service.BeforeGoalReviewCommitStep,
		},
	)
	if err != nil {
		return LoopDecisionResult{}, err
	}
	outcome := loopDispatchOutcome{Status: "replay"}
	if !result.Replayed {
		outcome = service.dispatchLoopRole(
			ctx,
			decision,
			input.RequestID,
			result.Round,
			input.RoleTargetOverride,
			loopDecisionFence{
				WorkspaceID:   input.WorkspaceID,
				ExecutionID:   result.ExecutionID,
				IssueID:       input.IssueID,
				CheckpointID:  input.CheckpointID,
				GraphRevision: input.ExpectedGraphRevision,
			},
		)
	}
	dispatchError := ""
	if outcome.Err != nil {
		dispatchError = outcome.Err.Error()
	}
	return LoopDecisionResult{
		ExecutionID:    result.ExecutionID,
		Round:          result.Round,
		Decision:       string(result.Decision),
		PendingGate:    string(result.PendingGate),
		Replayed:       result.Replayed,
		DispatchID:     outcome.DispatchID,
		DispatchStatus: outcome.Status,
		DispatchError:  dispatchError,
	}, nil
}

// resolveLoopSettings returns the current profile snapshot with a safe default
// when no resolver is configured (for example in focused unit tests).
func (service Service) resolveLoopSettings(
	ctx context.Context,
	workspaceID string,
) (executionbiz.LoopSettings, error) {
	if service.LoopSettings == nil {
		return executionbiz.NormalizeLoopSettings(executionbiz.LoopSettings{}), nil
	}
	settings, err := service.LoopSettings.ResolveLoopSettings(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, ErrServiceUnavailable) {
			return executionbiz.NormalizeLoopSettings(executionbiz.LoopSettings{}), nil
		}
		return executionbiz.LoopSettings{}, err
	}
	return executionbiz.NormalizeLoopSettings(settings), nil
}

func loopDecisionDigest(
	input LoopDecisionInput,
	decision executionbiz.LoopDecision,
) (string, error) {
	payload, err := json.Marshal(struct {
		CheckpointID          string `json:"checkpointId"`
		ExpectedGraphRevision int64  `json:"expectedGraphRevision"`
		Decision              string `json:"decision"`
		OverrideTargetID      string `json:"overrideTargetId,omitempty"`
		OverrideModel         string `json:"overrideModel,omitempty"`
		OverrideEffort        string `json:"overrideEffort,omitempty"`
	}{
		CheckpointID:          input.CheckpointID,
		ExpectedGraphRevision: input.ExpectedGraphRevision,
		Decision:              string(decision),
		OverrideTargetID:      input.RoleTargetOverride.AgentTargetID,
		OverrideModel:         input.RoleTargetOverride.Model,
		OverrideEffort:        input.RoleTargetOverride.ReasoningEffort,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}
