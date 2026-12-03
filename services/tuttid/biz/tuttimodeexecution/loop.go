package tuttimodeexecution

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrLoopDecisionRejected reports an illegal review-to-repair decision.
var ErrLoopDecisionRejected = errors.New("loop decision was rejected")

// LoopDecision is the user's explicit choice between targeted repair, an
// optional architecture decomposition before repair, and stopping for manual
// follow-up.
type LoopDecision string

const (
	LoopDecisionDirectRepair           LoopDecision = "direct_repair"
	LoopDecisionArchitectureThenRepair LoopDecision = "architecture_then_repair"
	LoopDecisionStopForManual          LoopDecision = "stop_for_manual"
)

// Valid reports whether the decision is one of the typed gate outcomes.
func (decision LoopDecision) Valid() bool {
	switch decision {
	case LoopDecisionDirectRepair, LoopDecisionArchitectureThenRepair,
		LoopDecisionStopForManual:
		return true
	default:
		return false
	}
}

// AdvancesRound reports whether the decision starts another repair round.
func (decision LoopDecision) AdvancesRound() bool {
	return decision == LoopDecisionDirectRepair ||
		decision == LoopDecisionArchitectureThenRepair
}

// GateKind identifies why the loop is waiting for a user decision. The empty
// value means no gate is pending.
type GateKind string

const (
	GateKindNone          GateKind = ""
	GateKindReviewVerdict GateKind = "review_verdict"
	GateKindCapReached    GateKind = "cap_reached"
)

// LoopState is the durable, execution-scoped goal-loop state. It keeps the
// bounded round counter, the last reviewer verdict, and the pending
// review-to-repair gate in one place so recovery never guesses.
type LoopState struct {
	WorkspaceID    string
	ExecutionID    string
	CurrentRound   int
	MaxRounds      int
	ExecutionMode  string
	GateMode       string
	LastVerdict    GoalReviewVerdict
	PendingGate    GateKind
	LastDecision   LoopDecision
	RolesSignature string
	// CheckpointID and GraphRevision identify the active checkpoint a gate
	// decision must fence against; they are read-only projections.
	CheckpointID  string
	GraphRevision int64
	UpdatedAt     time.Time
}

// LoopSettings is the profile snapshot an execution starts from. It follows
// the workspace Orchestrator role profile but never rewrites history.
type LoopSettings struct {
	MaxRounds      int
	ExecutionMode  string
	GateMode       string
	RolesSignature string
}

// PendingGateAfterVerdict computes the gate the next verdict must open. A
// satisfied goal closes the loop; a repair recommendation opens the decision
// gate, and an exhausted round budget forces manual follow-up instead.
func PendingGateAfterVerdict(
	verdict GoalReviewVerdict,
	currentRound int,
	maxRounds int,
) GateKind {
	if verdict == GoalReviewVerdictSatisfied {
		return GateKindNone
	}
	if maxRounds > 0 && currentRound >= maxRounds {
		return GateKindCapReached
	}
	return GateKindReviewVerdict
}

// Allows reports whether the pending gate accepts the decision.
func (kind GateKind) Allows(decision LoopDecision) bool {
	switch kind {
	case GateKindReviewVerdict:
		return decision.Valid()
	case GateKindCapReached:
		return decision == LoopDecisionStopForManual
	default:
		return false
	}
}

// LoopDecisionAdmission is one idempotent review-to-repair gate decision.
type LoopDecisionAdmission struct {
	// SourceSessionID fences agent CLI decisions to the execution owner.
	SourceSessionID       string
	WorkspaceID           string
	IssueID               string
	CheckpointID          string
	ExpectedGraphRevision int64
	RequestID             string
	InputSHA256           string
	ActorID               string
	Decision              LoopDecision
	Settings              LoopSettings
	Now                   time.Time
	BeforeStep            func(string) error
}

// LoopDecisionResult is the durable decision outcome.
type LoopDecisionResult struct {
	ExecutionID string       `json:"executionId"`
	Round       int          `json:"round"`
	Decision    LoopDecision `json:"decision"`
	PendingGate GateKind     `json:"pendingGate"`
	Replayed    bool         `json:"-"`
}

// NormalizeLoopDecision trims and validates a caller-supplied decision.
func NormalizeLoopDecision(value string) (LoopDecision, bool) {
	decision := LoopDecision(strings.TrimSpace(value))
	return decision, decision.Valid()
}

// NormalizeLoopSettings applies defaults and bounds to a profile snapshot.
func NormalizeLoopSettings(settings LoopSettings) LoopSettings {
	settings.ExecutionMode = strings.TrimSpace(settings.ExecutionMode)
	settings.GateMode = strings.TrimSpace(settings.GateMode)
	settings.RolesSignature = strings.TrimSpace(settings.RolesSignature)
	if settings.MaxRounds < 1 {
		settings.MaxRounds = 2
	}
	if settings.MaxRounds > 10 {
		settings.MaxRounds = 10
	}
	if settings.ExecutionMode == "" {
		settings.ExecutionMode = "single_agent"
	}
	if settings.GateMode == "" {
		settings.GateMode = "confirm_each_transition"
	}
	return settings
}

// LoopGateInstruction renders the agent-facing decision command for a wake.
func LoopGateInstruction(
	issueID string,
	checkpointID string,
	graphRevision int64,
	pending GateKind,
) string {
	if pending == GateKindNone {
		return ""
	}
	capNote := ""
	if pending == GateKindCapReached {
		capNote = "\nThe loop round cap is reached. Only stop_for_manual is legal."
	}
	return "\n\nA review-to-repair decision is pending" + capNote + `
Record the user's choice explicitly:
tutti plan issue loop-decision --issue-id ` + issueID + ` --checkpoint-id ` + checkpointID +
		` --expected-graph-revision ` + strconv.FormatInt(graphRevision, 10) +
		` --decision '<direct_repair|architecture_then_repair|stop_for_manual>' --request-id '<stable-request-id>'`
}
