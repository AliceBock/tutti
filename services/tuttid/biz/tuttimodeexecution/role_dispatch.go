package tuttimodeexecution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// ErrRoleDispatchRejected reports an illegal or stale role dispatch.
var ErrRoleDispatchRejected = errors.New("role dispatch was rejected")

// RoleDispatchStatus is the durable lifecycle of one Orchestrator role run.
type RoleDispatchStatus string

const (
	RoleDispatchPrepared   RoleDispatchStatus = "prepared"
	RoleDispatchDispatched RoleDispatchStatus = "dispatched"
	RoleDispatchSettled    RoleDispatchStatus = "settled"
	RoleDispatchFailed     RoleDispatchStatus = "failed"
)

// RoleDispatch is one durable delegated delivery session (repair planning,
// architecture decomposition, or single-agent repair).
type RoleDispatch struct {
	ID                    string
	WorkspaceID           string
	ExecutionID           string
	IssueID               string
	CheckpointID          string
	GraphRevision         int64
	Round                 int
	Role                  string
	Decision              LoopDecision
	ArchitectureSessionID string
	AgentTargetID         string
	Model                 string
	ReasoningEffort       string
	SessionID             string
	ClientSubmitID        string
	TurnID                string
	Status                RoleDispatchStatus
	FailureReason         string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	SettledAt             time.Time
}

// RoleDispatchAdmission prepares one delegated role session.
type RoleDispatchAdmission struct {
	DispatchID            string
	WorkspaceID           string
	ExecutionID           string
	IssueID               string
	CheckpointID          string
	GraphRevision         int64
	Round                 int
	Role                  string
	Decision              LoopDecision
	ArchitectureSessionID string
	AgentTargetID         string
	Model                 string
	ReasoningEffort       string
	SessionID             string
	ClientSubmitID        string
	Now                   time.Time
}

// RoleDispatchTarget creates and observes delegated role sessions.
type RoleDispatchTarget interface {
	ExecuteRole(context.Context, RoleLaunch) (RoleDelivery, error)
	ObserveRoleSession(context.Context, string, string) (RoleSessionObservation, error)
}

// RoleSessionObservation reports whether a delegated session is busy.
type RoleSessionObservation struct {
	Found   bool
	Busy    bool
	TurnID  string
	Settled bool
}

// RoleLaunch is the exact delegated session request.
type RoleLaunch struct {
	WorkspaceID           string
	IssueID               string
	ExecutionID           string
	DispatchID            string
	Role                  string
	Decision              LoopDecision
	Round                 int
	AgentTargetID         string
	Model                 string
	ReasoningEffort       string
	PermissionModeID      string
	SessionID             string
	ClientSubmitID        string
	Prompt                string
	ReadOnly              bool
	Cwd                   string
	ArchitectureSessionID string
}

// RoleDelivery is the canonical session/turn identity of a delegated run.
type RoleDelivery struct {
	CanonicalSessionID string
	CanonicalTurnID    string
	Settled            bool
}

// RoleDispatchSessionID derives the deterministic delegated session id.
func RoleDispatchSessionID(dispatchID string) string {
	return strings.TrimSpace(dispatchID) + ":session"
}

// RoleDispatchClientSubmitID derives the deterministic submit identity.
func RoleDispatchClientSubmitID(dispatchID string) string {
	return "tutti-role-dispatch:" + strings.TrimSpace(dispatchID)
}

// RoleDispatchID derives a stable dispatch id from the decision identity.
func RoleDispatchID(executionID string, round int, role string, requestID string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		strings.TrimSpace(executionID),
		strings.TrimSpace(role),
		strings.TrimSpace(requestID),
		itoa(round),
	}, "\x00")))
	return "role-" + hex.EncodeToString(sum[:8])
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 8)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// RoleRepairPrompt instructs a delegated repair planner or single executor.
func RoleRepairPrompt(input RoleRepairPromptInput) string {
	parallel := ""
	if strings.TrimSpace(input.ExecutionMode) == "multi_agent" {
		parallel = "\nThis workspace runs multi-agent execution: break the selected findings " +
			"into independently verifiable tickets with my-to-tickets, then hand each ticket " +
			"to my-executing-agent-plan. Keep ownership boundaries explicit."
	}
	architecture := ""
	if strings.TrimSpace(input.ArchitectureSessionID) != "" {
		architecture = "\nArchitecture decomposition session: " +
			strings.TrimSpace(input.ArchitectureSessionID) + "\nUse its decomposition output as repair-planning input."
	}
	return `You are the delegated repair planner for a Tutti Mode delivery loop.

Issue: ` + input.IssueID + `
Checkpoint: ` + input.CheckpointID + `
Graph revision: ` + itoa(int(input.GraphRevision)) + `
Loop round: ` + itoa(input.Round) + `
Review summary: ` + input.ReviewSummary + architecture + parallel + `

Run the my-fixing-issues workflow for the findings described by the review
summary. Select the exact Finding IDs you will fix and apply targeted changes in
the active worktree.

Do not mutate or schedule the Issue from this delegated session: the source
Tutti Mode session owns graph advancement after your turn settles. Do not merge,
push, or invent a checkpoint. Report the files changed and verification evidence
so the source session can decide the next graph step.`
}

// RoleArchitecturePrompt instructs a read-only architecture decomposition.
func RoleArchitecturePrompt(input RoleArchitecturePromptInput) string {
	return `You are the read-only architecture advisor for a Tutti Mode delivery loop.

Issue: ` + input.IssueID + `
Checkpoint: ` + input.CheckpointID + `
Graph revision: ` + itoa(int(input.GraphRevision)) + `
Review summary: ` + input.ReviewSummary + `

Run the my-improve-codebase-architecture analysis for the affected area. Read
the current worktree and callers; do not modify code, do not mutate the Issue,
and do not schedule Runs. Return a structural decomposition: the coupling or
design conflict, the affected callers, and the exact repair steps that should
feed the repair planner. The daemon dispatches repair after this turn settles.`
}

// RoleRepairPromptInput carries repair prompt evidence.
type RoleRepairPromptInput struct {
	IssueID               string
	CheckpointID          string
	GraphRevision         int64
	Round                 int
	ReviewSummary         string
	ArchitectureSessionID string
	ExecutionMode         string
}

// RoleArchitecturePromptInput carries architecture prompt evidence.
type RoleArchitecturePromptInput struct {
	IssueID       string
	CheckpointID  string
	GraphRevision int64
	ReviewSummary string
}
