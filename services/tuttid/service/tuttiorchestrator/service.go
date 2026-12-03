// Package tuttimodeorchestrator owns the workspace-level Orchestrator role
// profile application rules: normalization, live Agent target validation, and
// reviewer resolution for the durable Tutti Mode execution core.
package tuttimodeorchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	agenttargetbiz "github.com/tutti-os/tutti/services/tuttid/biz/agenttarget"
	orchestratorprofilebiz "github.com/tutti-os/tutti/services/tuttid/biz/orchestratorprofile"
	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
)

var (
	// ErrServiceUnavailable reports a missing durable store.
	ErrServiceUnavailable = errors.New("orchestrator role profile service is unavailable")
	// ErrUnknownAgentTarget rejects a role binding to an unregistered target.
	ErrUnknownAgentTarget = errors.New("orchestrator role agent target is not registered")
	// ErrDisabledAgentTarget rejects a role binding to a disabled target.
	ErrDisabledAgentTarget = errors.New("orchestrator role agent target is disabled")
)

// Store is the narrow durable seam for the workspace role profile.
type Store interface {
	GetOrchestratorRoleProfile(
		context.Context, string,
	) (orchestratorprofilebiz.Profile, bool, error)
	PutOrchestratorRoleProfile(
		context.Context, orchestratorprofilebiz.Profile,
	) (orchestratorprofilebiz.Profile, error)
}

// AgentTargetCatalog validates role bindings against registered targets.
type AgentTargetCatalog interface {
	List(context.Context) ([]agenttargetbiz.Target, error)
}

// Service applies Orchestrator role profile rules.
type Service struct {
	Store   Store
	Targets AgentTargetCatalog
}

// Update is one complete replacement of the workspace profile.
type Update struct {
	ExecutionMode string
	MaxLoopRounds int
	GateMode      string
	Roles         map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment
}

// Get returns the saved profile, or the workspace default when none exists.
func (service Service) Get(
	ctx context.Context,
	workspaceID string,
) (orchestratorprofilebiz.Profile, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return orchestratorprofilebiz.Profile{}, orchestratorprofilebiz.ErrInvalidProfile
	}
	if service.Store == nil {
		return orchestratorprofilebiz.Profile{}, ErrServiceUnavailable
	}
	profile, found, err := service.Store.GetOrchestratorRoleProfile(ctx, workspaceID)
	if err != nil {
		return orchestratorprofilebiz.Profile{}, err
	}
	if !found {
		return orchestratorprofilebiz.Empty(workspaceID), nil
	}
	return orchestratorprofilebiz.Normalize(profile)
}

// Put validates and persists one complete profile replacement.
func (service Service) Put(
	ctx context.Context,
	workspaceID string,
	update Update,
) (orchestratorprofilebiz.Profile, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return orchestratorprofilebiz.Profile{}, orchestratorprofilebiz.ErrInvalidProfile
	}
	if service.Store == nil {
		return orchestratorprofilebiz.Profile{}, ErrServiceUnavailable
	}
	profile, err := orchestratorprofilebiz.Normalize(orchestratorprofilebiz.Profile{
		WorkspaceID:   workspaceID,
		ExecutionMode: orchestratorprofilebiz.ExecutionMode(update.ExecutionMode),
		MaxLoopRounds: update.MaxLoopRounds,
		GateMode:      orchestratorprofilebiz.GateMode(update.GateMode),
		Roles:         cloneRoles(update.Roles),
	})
	if err != nil {
		return orchestratorprofilebiz.Profile{}, err
	}
	if err := service.validateTargets(ctx, profile); err != nil {
		return orchestratorprofilebiz.Profile{}, err
	}
	return service.Store.PutOrchestratorRoleProfile(ctx, profile)
}

// ResolveReviewerAssignment returns the configured independent reviewer, if
// any. Execution dispatch uses it on every round so a profile edit takes
// effect on the next Goal Review without restarting tuttid.
func (service Service) ResolveReviewerAssignment(
	ctx context.Context,
	workspaceID string,
) (orchestratorprofilebiz.Assignment, bool, error) {
	profile, err := service.Get(ctx, workspaceID)
	if err != nil {
		return orchestratorprofilebiz.Assignment{}, false, err
	}
	assignment, ok := profile.ReviewerAssignment()
	return assignment, ok, nil
}

// ResolveLoopSettings projects the profile's loop controls into the execution
// loop vocabulary used by the durable review-to-repair gate.
func (service Service) ResolveLoopSettings(
	ctx context.Context,
	workspaceID string,
) (executionbiz.LoopSettings, error) {
	profile, err := service.Get(ctx, workspaceID)
	if err != nil {
		return executionbiz.LoopSettings{}, err
	}
	return executionbiz.NormalizeLoopSettings(executionbiz.LoopSettings{
		MaxRounds:      profile.EffectiveMaxLoopRounds(),
		ExecutionMode:  string(profile.ExecutionMode),
		GateMode:       string(profile.GateMode),
		RolesSignature: profile.Signature(),
	}), nil
}

// ResolveRoleAssignment returns one configured role binding, if assigned.
func (service Service) ResolveRoleAssignment(
	ctx context.Context,
	workspaceID string,
	role string,
) (orchestratorprofilebiz.Assignment, bool, error) {
	profile, err := service.Get(ctx, workspaceID)
	if err != nil {
		return orchestratorprofilebiz.Assignment{}, false, err
	}
	assignment, ok := profile.Roles[orchestratorprofilebiz.Role(role)]
	if !ok || !assignment.Assigned() {
		return orchestratorprofilebiz.Assignment{}, false, nil
	}
	return assignment, true, nil
}

// ValidateRoleTarget checks a one-off override against the same catalog as saved roles.
func (service Service) ValidateRoleTarget(ctx context.Context, agentTargetID string) error {
	id := strings.TrimSpace(agentTargetID)
	if id == "" {
		return ErrUnknownAgentTarget
	}
	if service.Targets == nil {
		return nil
	}
	targets, err := service.loadTargets(ctx)
	if err != nil {
		return err
	}
	return validateAgentTarget(targets, id)
}

func (service Service) validateTargets(
	ctx context.Context,
	profile orchestratorprofilebiz.Profile,
) error {
	if service.Targets == nil || len(profile.Roles) == 0 {
		return nil
	}
	targets, err := service.loadTargets(ctx)
	if err != nil {
		return err
	}
	for role, assignment := range profile.Roles {
		if assignment.Assigned() {
			if err := validateAgentTarget(targets, assignment.AgentTargetID); err != nil {
				return fmt.Errorf("%s %w", role, err)
			}
		}
	}
	return nil
}

func (service Service) loadTargets(ctx context.Context) (map[string]agenttargetbiz.Target, error) {
	targets, err := service.Targets.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list agent targets: %w", err)
	}
	byID := make(map[string]agenttargetbiz.Target, len(targets))
	for _, target := range targets {
		byID[strings.TrimSpace(target.ID)] = target
	}
	return byID, nil
}

func validateAgentTarget(targets map[string]agenttargetbiz.Target, id string) error {
	target, found := targets[id]
	if !found {
		return fmt.Errorf("target %q: %w", id, ErrUnknownAgentTarget)
	}
	if !target.Enabled {
		return fmt.Errorf("target %q: %w", id, ErrDisabledAgentTarget)
	}
	return nil
}

func cloneRoles(
	roles map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment,
) map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment {
	if roles == nil {
		return map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment{}
	}
	cloned := make(map[orchestratorprofilebiz.Role]orchestratorprofilebiz.Assignment, len(roles))
	for role, assignment := range roles {
		cloned[role] = assignment
	}
	return cloned
}
