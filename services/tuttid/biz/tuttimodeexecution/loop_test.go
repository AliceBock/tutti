package tuttimodeexecution

import (
	"strings"
	"testing"
)

func TestPendingGateAfterVerdict(t *testing.T) {
	tests := []struct {
		name    string
		verdict GoalReviewVerdict
		round   int
		max     int
		want    GateKind
	}{
		{"satisfied closes", GoalReviewVerdictSatisfied, 0, 2, GateKindNone},
		{"repair recommended", GoalReviewVerdictMoreWork, 0, 2, GateKindReviewVerdict},
		{"inconclusive opens gate", GoalReviewVerdictUnknown, 1, 2, GateKindReviewVerdict},
		{"cap reached", GoalReviewVerdictMoreWork, 2, 2, GateKindCapReached},
		{"cap exceeded", GoalReviewVerdictMoreWork, 3, 2, GateKindCapReached},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := PendingGateAfterVerdict(test.verdict, test.round, test.max); got != test.want {
				t.Fatalf("PendingGateAfterVerdict() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestGateAllowsOnlyTypedDecisions(t *testing.T) {
	if !GateKindReviewVerdict.Allows(LoopDecisionDirectRepair) ||
		!GateKindReviewVerdict.Allows(LoopDecisionArchitectureThenRepair) ||
		!GateKindReviewVerdict.Allows(LoopDecisionStopForManual) {
		t.Fatal("review_verdict gate must accept every typed decision")
	}
	if GateKindCapReached.Allows(LoopDecisionDirectRepair) ||
		GateKindCapReached.Allows(LoopDecisionArchitectureThenRepair) {
		t.Fatal("cap_reached gate must reject repair decisions")
	}
	if !GateKindCapReached.Allows(LoopDecisionStopForManual) {
		t.Fatal("cap_reached gate must accept stop_for_manual")
	}
	if GateKindNone.Allows(LoopDecisionDirectRepair) {
		t.Fatal("no pending gate must reject decisions")
	}
}

func TestNormalizeLoopSettingsAppliesBounds(t *testing.T) {
	settings := NormalizeLoopSettings(LoopSettings{})
	if settings.MaxRounds != 2 ||
		settings.ExecutionMode != "single_agent" ||
		settings.GateMode != "confirm_each_transition" {
		t.Fatalf("default settings = %#v", settings)
	}
	settings = NormalizeLoopSettings(LoopSettings{MaxRounds: 99})
	if settings.MaxRounds != 10 {
		t.Fatalf("bounded settings = %#v", settings)
	}
}

func TestLoopGateInstructionMentionsTheTypedCommand(t *testing.T) {
	instruction := LoopGateInstruction("issue-1", "checkpoint-1", 4, GateKindReviewVerdict)
	for _, required := range []string{
		"tutti plan issue loop-decision",
		"--issue-id issue-1",
		"--checkpoint-id checkpoint-1",
		"--expected-graph-revision 4",
		"--decision",
	} {
		if !strings.Contains(instruction, required) {
			t.Fatalf("instruction is missing %q: %s", required, instruction)
		}
	}
	capInstruction := LoopGateInstruction(
		"issue-1", "checkpoint-1", 4, GateKindCapReached,
	)
	if !strings.Contains(capInstruction, "Only stop_for_manual is legal") {
		t.Fatalf("cap instruction = %s", capInstruction)
	}
	if LoopGateInstruction("issue-1", "checkpoint-1", 4, GateKindNone) != "" {
		t.Fatal("no gate must render no instruction")
	}
}
