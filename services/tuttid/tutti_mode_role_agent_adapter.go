package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	agenthost "github.com/tutti-os/tutti/packages/agent/host"
	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

// tuttiModeRoleAgentAdapter creates delegated Orchestrator role sessions.
// The source Tutti Mode session keeps graph-mutation authority; delegated
// sessions perform the requested repair or architecture work and settle.
type tuttiModeRoleAgentAdapter struct {
	Host     tuttiModeMainWakeHost
	Sessions tuttiModeReviewerSessionCreator
	Turns    interface {
		GetLatestTurn(context.Context, string, string) (agentactivitybiz.Turn, bool, error)
	}
}

func (adapter tuttiModeRoleAgentAdapter) ExecuteRole(
	ctx context.Context,
	launch executionbiz.RoleLaunch,
) (executionbiz.RoleDelivery, error) {
	if adapter.Sessions == nil {
		return executionbiz.RoleDelivery{},
			tuttimodeexecutionservice.ErrServiceUnavailable
	}
	title := "Tutti Mode Repair"
	if launch.Role == "architecture_advisor" {
		title = "Tutti Mode Architecture Review"
	}
	visible := false
	var permissionModeID *string
	strictPermissionMode := false
	if launch.ReadOnly {
		readOnly := "read-only"
		permissionModeID = &readOnly
		strictPermissionMode = true
	} else if trimmed := strings.TrimSpace(launch.PermissionModeID); trimmed != "" {
		permissionModeID = &trimmed
	}
	result, err := adapter.Sessions.CreateWithResult(
		ctx,
		strings.TrimSpace(launch.WorkspaceID),
		agentservice.CreateSessionInput{
			AgentSessionID:       strings.TrimSpace(launch.SessionID),
			AgentTargetID:        strings.TrimSpace(launch.AgentTargetID),
			Model:                optionalString(launch.Model),
			ReasoningEffort:      optionalString(launch.ReasoningEffort),
			InitialContent:       []agentservice.PromptContentBlock{{Type: "text", Text: launch.Prompt}},
			ClientSubmitID:       strings.TrimSpace(launch.ClientSubmitID),
			AgentTools:           []string{"shell"},
			PermissionModeID:     permissionModeID,
			StrictPermissionMode: strictPermissionMode,
			Title:                &title,
			Visible:              &visible,
			Cwd:                  optionalString(launch.Cwd),
			Metadata: map[string]any{
				"tuttiModeRoleDispatch":        true,
				"tuttiModeRoleDispatchId":      launch.DispatchID,
				"tuttiModeRoleDispatchRole":    launch.Role,
				"tuttiModeRoleDispatchIssueId": launch.IssueID,
			},
		},
	)
	if err != nil {
		return executionbiz.RoleDelivery{}, err
	}
	turnID := strings.TrimSpace(result.TurnID)
	if turnID == "" {
		return executionbiz.RoleDelivery{},
			fmt.Errorf("%w: role launch returned no canonical Turn",
				agentservice.ErrSubmitDeliveryUnknown)
	}
	canonicalSessionID := strings.TrimSpace(result.Session.ID)
	if canonicalSessionID == "" {
		canonicalSessionID = strings.TrimSpace(launch.SessionID)
	}
	if canonicalSessionID != strings.TrimSpace(launch.SessionID) {
		return executionbiz.RoleDelivery{},
			fmt.Errorf("%w: role launch returned a different canonical Session",
				agentservice.ErrSubmitDeliveryUnknown)
	}
	return executionbiz.RoleDelivery{
		CanonicalSessionID: canonicalSessionID,
		CanonicalTurnID:    turnID,
	}, nil
}

func (adapter tuttiModeRoleAgentAdapter) ObserveRoleSession(
	ctx context.Context,
	workspaceID string,
	sessionID string,
) (executionbiz.RoleSessionObservation, error) {
	if adapter.Host == nil {
		return executionbiz.RoleSessionObservation{}, nil
	}
	result, err := adapter.Host.GetSession(ctx, agenthost.SessionRef{
		WorkspaceID: workspaceID, AgentSessionID: sessionID,
	})
	if err != nil {
		if errorsIsSessionNotFound(err) {
			return executionbiz.RoleSessionObservation{}, nil
		}
		return executionbiz.RoleSessionObservation{}, err
	}
	observation := executionbiz.RoleSessionObservation{
		Found:  true,
		TurnID: strings.TrimSpace(result.Canonical.ActiveTurnID),
	}
	observation.Busy = observation.TurnID != ""
	if observation.Busy || adapter.Turns == nil {
		return observation, nil
	}
	turn, found, err := adapter.Turns.GetLatestTurn(ctx, workspaceID, sessionID)
	if err != nil {
		return observation, err
	}
	if found {
		observation.TurnID = turn.TurnID
		observation.Settled = turn.Phase == agentactivitybiz.TurnPhaseSettled
	}
	return observation, nil
}

type tuttiModeRoleTurnSettler interface {
	SettleRoleDispatch(context.Context, string, string, string) error
}

// tuttiModeRoleTurnObserver chains a settled architecture decomposition into
// the repair dispatch and wakes the source session after repair settles.
type tuttiModeRoleTurnObserver struct {
	Settlements tuttiModeRoleTurnSettler
}

func (observer tuttiModeRoleTurnObserver) ObserveRootTurnSettled(
	ctx context.Context,
	workspaceID string,
	sessionID string,
	turn agentactivitybiz.Turn,
) {
	if observer.Settlements == nil ||
		strings.TrimSpace(turn.Phase) != agentactivitybiz.TurnPhaseSettled ||
		strings.TrimSpace(turn.TurnID) == "" || turn.SettledAtUnixMS <= 0 {
		return
	}
	err := observer.Settlements.SettleRoleDispatch(
		ctx, workspaceID, sessionID, turn.TurnID,
	)
	if err == nil ||
		errors.Is(err, executionbiz.ErrExecutionNotFound) ||
		errors.Is(err, executionbiz.ErrRoleDispatchRejected) {
		return
	}
	slog.WarnContext(
		ctx,
		"settle Tutti mode role dispatch failed",
		"event", "tutti_mode_execution.role_dispatch_settlement_failed",
		"workspaceId", workspaceID,
		"agentSessionId", sessionID,
		"turnId", turn.TurnID,
		"error", err,
	)
}

var _ executionbiz.RoleDispatchTarget = tuttiModeRoleAgentAdapter{}
var _ agentservice.RootTurnObserver = tuttiModeRoleTurnObserver{}
