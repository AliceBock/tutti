package tuttimodeplan

import (
	"context"
	"strings"
	"testing"

	executionbiz "github.com/tutti-os/tutti/services/tuttid/biz/tuttimodeexecution"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/framework"
	tuttimodeexecutionservice "github.com/tutti-os/tutti/services/tuttid/service/tuttimodeexecution"
)

type recordingLoopDecisions struct {
	input  tuttimodeexecutionservice.LoopDecisionInput
	result tuttimodeexecutionservice.LoopDecisionResult
	err    error
	calls  int
}

func (decisions *recordingLoopDecisions) DecideLoop(
	_ context.Context,
	input tuttimodeexecutionservice.LoopDecisionInput,
) (tuttimodeexecutionservice.LoopDecisionResult, error) {
	decisions.calls++
	decisions.input = input
	return decisions.result, decisions.err
}

func TestLoopDecisionCommandIsRegisteredOnlyWhenWired(t *testing.T) {
	provider := NewProviderWithExecutionSnapshot(
		nil, &recordingPlans{}, nil, &recordingIssueScheduler{},
		&recordingIssueMutator{}, &recordingIssueAcknowledger{},
		&recordingIssueDetails{}, &recordingExecutionReads{},
	)
	for _, command := range provider.Commands() {
		if command.Capability.ID == appID+".plan.issue.loop-decision" {
			t.Fatal("loop-decision command is registered without a loop service")
		}
	}
	wired := provider.WithLoopDecisions(&recordingLoopDecisions{})
	var found bool
	for _, command := range wired.Commands() {
		if command.Capability.ID == appID+".plan.issue.loop-decision" {
			found = true
		}
	}
	if !found {
		t.Fatal("loop-decision command is missing after wiring the loop service")
	}
}

func TestRunIssueLoopDecisionMapsTypedDecision(t *testing.T) {
	decisions := &recordingLoopDecisions{
		result: tuttimodeexecutionservice.LoopDecisionResult{
			ExecutionID: "execution-1", Round: 2,
			Decision: "architecture_then_repair",
		},
	}
	result, err := (Provider{loopDecisions: decisions}).runIssueLoopDecision(
		context.Background(),
		framework.InvokeContext{
			WorkspaceID: "workspace-1",
			Request: cliservice.InvokeRequest{Context: cliservice.InvokeContext{
				AgentSessionID: " source-session ",
			}},
		},
		issueLoopDecisionInput{
			IssueID: "issue-1", CheckpointID: "checkpoint-1",
			ExpectedGraphRevision: 7, RequestID: "decision-1",
			Decision: "architecture_then_repair",
		},
	)
	if err != nil {
		t.Fatalf("runIssueLoopDecision() error = %v", err)
	}
	if decisions.calls != 1 ||
		decisions.input.WorkspaceID != "workspace-1" ||
		decisions.input.IssueID != "issue-1" ||
		decisions.input.CheckpointID != "checkpoint-1" ||
		decisions.input.ExpectedGraphRevision != 7 ||
		decisions.input.RequestID != "decision-1" ||
		decisions.input.ActorID != "source-session" ||
		decisions.input.SourceSessionID != "source-session" ||
		decisions.input.Decision != "architecture_then_repair" {
		t.Fatalf("service input = %#v", decisions.input)
	}
	output, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("output = %T", result)
	}
	if output["executionId"] != "execution-1" || output["round"] != 2 ||
		output["decision"] != "architecture_then_repair" {
		t.Fatalf("output = %#v", output)
	}
}

func TestRunIssueLoopDecisionReportsRejections(t *testing.T) {
	results := &recordingLoopDecisions{
		err: executionbiz.ErrLoopDecisionRejected,
	}
	_, err := (Provider{loopDecisions: results}).runIssueLoopDecision(
		context.Background(),
		framework.InvokeContext{
			WorkspaceID: "workspace-1",
			Request: cliservice.InvokeRequest{Context: cliservice.InvokeContext{
				AgentSessionID: "source-session",
			}},
		},
		issueLoopDecisionInput{
			IssueID: "issue-1", CheckpointID: "checkpoint-1",
			ExpectedGraphRevision: 7, RequestID: "decision-1",
			Decision: "direct_repair",
		},
	)
	if err == nil {
		t.Fatal("runIssueLoopDecision() error = nil, want rejection")
	}
	if !strings.Contains(err.Error(), "pending gate") {
		t.Fatalf("error = %v, want a pending-gate rejection", err)
	}
}
