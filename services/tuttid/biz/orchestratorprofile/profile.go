// Package orchestratorprofile defines the durable Tutti Mode Orchestrator role
// assignment table. It binds my-superpowers delivery roles to launchable Agent
// targets without hardcoding a provider.
package orchestratorprofile

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Role is one workflow stage that the Orchestrator can bind to an Agent target.
type Role string

const (
	RolePlanner             Role = "planner"
	RoleExecutor            Role = "executor"
	RoleReviewer            Role = "reviewer"
	RoleRepairPlanner       Role = "repair_planner"
	RoleArchitectureAdvisor Role = "architecture_advisor"
)

// Roles lists every configurable role in canonical order.
func Roles() []Role {
	return []Role{
		RolePlanner,
		RoleExecutor,
		RoleReviewer,
		RoleRepairPlanner,
		RoleArchitectureAdvisor,
	}
}

func (role Role) Valid() bool {
	switch role {
	case RolePlanner, RoleExecutor, RoleReviewer, RoleRepairPlanner,
		RoleArchitectureAdvisor:
		return true
	default:
		return false
	}
}

// Assignment is one role's launch tuple. Model and ReasoningEffort are
// optional; an empty value inherits the target's default.
type Assignment struct {
	AgentTargetID    string `json:"agentTargetId,omitempty"`
	Model            string `json:"model,omitempty"`
	ReasoningEffort  string `json:"reasoningEffort,omitempty"`
	PermissionModeID string `json:"permissionModeId,omitempty"`
}

// Assigned reports whether the binding selects an Agent target.
func (assignment Assignment) Assigned() bool {
	return strings.TrimSpace(assignment.AgentTargetID) != ""
}

func (assignment Assignment) normalized() Assignment {
	return Assignment{
		AgentTargetID:    strings.TrimSpace(assignment.AgentTargetID),
		Model:            strings.TrimSpace(assignment.Model),
		ReasoningEffort:  strings.TrimSpace(assignment.ReasoningEffort),
		PermissionModeID: strings.TrimSpace(assignment.PermissionModeID),
	}
}

func (assignment Assignment) validate(role Role) error {
	if assignment.Model != "" && !assignment.Assigned() {
		return fmt.Errorf("%s model requires an agentTargetId: %w", role, ErrInvalidProfile)
	}
	if assignment.ReasoningEffort != "" && !assignment.Assigned() {
		return fmt.Errorf("%s reasoningEffort requires an agentTargetId: %w", role, ErrInvalidProfile)
	}
	if assignment.PermissionModeID != "" && !assignment.Assigned() {
		return fmt.Errorf("%s permissionModeId requires an agentTargetId: %w", role, ErrInvalidProfile)
	}
	return nil
}

// ExecutionMode selects whether a plan/repair bridge also runs
// my-to-tickets for parallel multi-worker execution.
type ExecutionMode string

const (
	ExecutionModeSingleAgent ExecutionMode = "single_agent"
	ExecutionModeMultiAgent  ExecutionMode = "multi_agent"
)

func (mode ExecutionMode) Valid() bool {
	return mode == ExecutionModeSingleAgent || mode == ExecutionModeMultiAgent
}

// GateMode controls whether every review-to-repair transition needs an
// explicit user decision.
type GateMode string

const (
	GateModeConfirmEachTransition  GateMode = "confirm_each_transition"
	GateModeAutoUntilDecisionOrCap GateMode = "auto_until_decision_or_cap"
)

func (mode GateMode) Valid() bool {
	return mode == GateModeConfirmEachTransition ||
		mode == GateModeAutoUntilDecisionOrCap
}

const (
	// DefaultMaxLoopRounds bounds repair rounds when the profile does not set
	// one. The user-facing cap prevents an unattended loop from spinning.
	DefaultMaxLoopRounds = 2
	// MaxMaxLoopRounds is the largest accepted cap.
	MaxMaxLoopRounds = 10
)

var ErrInvalidProfile = errors.New("orchestrator role profile is invalid")

// Profile is the durable workspace-level Orchestrator configuration. Executions
// snapshot it at materialization so later profile edits never rewrite history.
type Profile struct {
	WorkspaceID   string              `json:"workspaceId,omitempty"`
	ExecutionMode ExecutionMode       `json:"executionMode"`
	MaxLoopRounds int                 `json:"maxLoopRounds"`
	GateMode      GateMode            `json:"gateMode"`
	Roles         map[Role]Assignment `json:"roles"`
}

// Empty returns the default profile for a workspace.
func Empty(workspaceID string) Profile {
	return Profile{
		WorkspaceID:   strings.TrimSpace(workspaceID),
		ExecutionMode: ExecutionModeSingleAgent,
		MaxLoopRounds: DefaultMaxLoopRounds,
		GateMode:      GateModeConfirmEachTransition,
		Roles:         map[Role]Assignment{},
	}
}

// Normalize trims values and applies defaults. It never mutates the input map.
func Normalize(profile Profile) (Profile, error) {
	normalized := Profile{
		WorkspaceID:   strings.TrimSpace(profile.WorkspaceID),
		ExecutionMode: profile.ExecutionMode,
		MaxLoopRounds: profile.MaxLoopRounds,
		GateMode:      profile.GateMode,
		Roles:         make(map[Role]Assignment, len(profile.Roles)),
	}
	if normalized.ExecutionMode == "" {
		normalized.ExecutionMode = ExecutionModeSingleAgent
	}
	if normalized.GateMode == "" {
		normalized.GateMode = GateModeConfirmEachTransition
	}
	if normalized.MaxLoopRounds == 0 {
		normalized.MaxLoopRounds = DefaultMaxLoopRounds
	}
	if normalized.WorkspaceID == "" {
		return Profile{}, fmt.Errorf("workspace id is required: %w", ErrInvalidProfile)
	}
	if !normalized.ExecutionMode.Valid() {
		return Profile{}, fmt.Errorf("executionMode %q is unsupported: %w",
			normalized.ExecutionMode, ErrInvalidProfile)
	}
	if !normalized.GateMode.Valid() {
		return Profile{}, fmt.Errorf("gateMode %q is unsupported: %w",
			normalized.GateMode, ErrInvalidProfile)
	}
	if normalized.MaxLoopRounds < 1 || normalized.MaxLoopRounds > MaxMaxLoopRounds {
		return Profile{}, fmt.Errorf("maxLoopRounds must be between 1 and %d: %w",
			MaxMaxLoopRounds, ErrInvalidProfile)
	}
	for role, assignment := range profile.Roles {
		if !role.Valid() {
			return Profile{}, fmt.Errorf("role %q is unsupported: %w", role, ErrInvalidProfile)
		}
		assignment = assignment.normalized()
		if err := assignment.validate(role); err != nil {
			return Profile{}, err
		}
		normalized.Roles[role] = assignment
	}
	return normalized, nil
}

// ReviewerAssignment resolves the configured independent reviewer. The second
// result is false when no reviewer role is bound.
func (profile Profile) ReviewerAssignment() (Assignment, bool) {
	assignment, ok := profile.Roles[RoleReviewer]
	if !ok || !assignment.Assigned() {
		return Assignment{}, false
	}
	return assignment, true
}

// EffectiveMaxLoopRounds is the positive cap, falling back to the default.
func (profile Profile) EffectiveMaxLoopRounds() int {
	if profile.MaxLoopRounds < 1 {
		return DefaultMaxLoopRounds
	}
	return profile.MaxLoopRounds
}

// Signature is a stable, order-independent representation used in review launch
// payloads and audit records.
func (profile Profile) Signature() string {
	roles := Roles()
	parts := make([]string, 0, len(roles))
	for _, role := range roles {
		assignment, ok := profile.Roles[role]
		if !ok || !assignment.Assigned() {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s/%s/%s", role,
			assignment.AgentTargetID, assignment.Model, assignment.ReasoningEffort))
	}
	sort.Strings(parts)
	return strings.Join(parts, ";")
}
