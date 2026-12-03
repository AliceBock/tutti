package conformance

import (
	"context"
	"fmt"
	"strings"
)

// OrchestratorLoopCatalog verifies the workspace Orchestrator role resolution
// and the durable review-to-repair gate through the public Driver seam.
func OrchestratorLoopCatalog() []Scenario {
	return []Scenario{
		{
			Name: "ReviewerRoleProfileOverridesLaunchAndGateAdvancesOnce",
			run:  runReviewerRoleProfileOverridesLaunchAndGateAdvancesOnce,
		},
		{
			Name: "RoleDispatchUsesOverrideAndChainsArchitecture",
			run:  runRoleDispatchUsesOverrideAndChainsArchitecture,
		},
		{
			Name: "ReviewVerdictRejectsStaleTargetBinding",
			run:  runReviewVerdictRejectsStaleTargetBinding,
		},
	}
}

func runReviewerRoleProfileOverridesLaunchAndGateAdvancesOnce(
	ctx context.Context,
	driver Driver,
) error {
	fixture, issueID, snapshot, err := reachGoalReview(
		ctx, driver, "orchestrator-role", "independent", "review-target",
	)
	if err != nil {
		return err
	}
	if len(snapshot.Reviews) != 1 {
		return fmt.Errorf("prepared reviews = %#v, want exactly one", snapshot.Reviews)
	}
	prepared := snapshot.Reviews[0]
	if err := driver.ConfigureOrchestratorProfile(ctx, OrchestratorProfile{
		WorkspaceID:   fixture.WorkspaceID,
		ExecutionMode: "multi_agent",
		MaxRounds:     2,
		GateMode:      "confirm_each_transition",
		Roles: map[string]OrchestratorRoleAssignment{
			"reviewer": {
				AgentTargetID:   "profile-reviewer",
				Model:           "gpt-5.1",
				ReasoningEffort: "high",
			},
		},
	}); err != nil {
		return fmt.Errorf("ConfigureOrchestratorProfile() error = %w", err)
	}
	if err := driver.RecoverReviewers(
		ctx, fixture.WorkspaceID, "orchestrator-owner",
	); err != nil {
		return fmt.Errorf("RecoverReviewers() error = %w", err)
	}
	launch, found := driver.ReviewerLaunch(
		ctx, fixture.WorkspaceID, issueID, prepared.ReviewID,
	)
	if !found {
		return fmt.Errorf("reviewer launch was not recorded for %q", prepared.ReviewID)
	}
	if launch.AgentTargetID != "profile-reviewer" ||
		launch.Model != "gpt-5.1" ||
		launch.ReasoningEffort != "high" {
		return fmt.Errorf(
			"reviewer launch tuple = %q/%q/%q, want the configured profile",
			launch.AgentTargetID, launch.Model, launch.ReasoningEffort,
		)
	}
	for _, want := range []string{
		"Settled delivery target",
		"Plan revision: plan-revision-settled",
		"Baseline ref: 8d117dc",
		"Worktree: /worktrees/conformance",
	} {
		if !strings.Contains(launch.Prompt, want) {
			return fmt.Errorf("reviewer prompt is missing %q:\n%s", want, launch.Prompt)
		}
	}
	_, canonicalTurnID, found := driver.ReviewerCanonicalIdentity(
		prepared.ClientSubmitID,
	)
	if !found || canonicalTurnID == "" {
		return fmt.Errorf("canonical reviewer turn is unavailable")
	}
	verdict, err := driver.SubmitReviewerVerdict(ctx, ReviewerVerdictInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		ReviewID:              prepared.ReviewID,
		ReviewSessionID:       prepared.SessionID,
		ReviewTurnID:          canonicalTurnID,
		CheckpointID:          prepared.CheckpointID,
		ExpectedGraphRevision: snapshot.Execution.GraphRevision,
		RequestID:             "orchestrator-verdict-1",
		Verdict:               "more_work_required",
		Summary:               "The acceptance evidence still fails.",
	})
	if err != nil {
		return fmt.Errorf("SubmitReviewerVerdict() error = %w", err)
	}
	if verdict.Verdict != "more_work_required" {
		return fmt.Errorf("verdict = %#v", verdict)
	}
	state, found, err := driver.GetLoopState(ctx, fixture.WorkspaceID, issueID)
	if err != nil || !found {
		return fmt.Errorf("GetLoopState() found=%v error=%w", found, err)
	}
	if state.MaxRounds != 2 || state.ExecutionMode != "multi_agent" ||
		state.LastVerdict != "more_work_required" ||
		state.PendingGate != "review_verdict" ||
		state.CheckpointID == "" || state.GraphRevision < 1 {
		return fmt.Errorf("loop state after verdict = %#v", state)
	}
	decision, err := driver.DecideLoop(ctx, LoopDecisionInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		CheckpointID:          state.CheckpointID,
		ExpectedGraphRevision: state.GraphRevision,
		RequestID:             "orchestrator-decision-1",
		Decision:              "direct_repair",
	})
	if err != nil {
		return fmt.Errorf("DecideLoop() error = %w", err)
	}
	if decision.Round != 1 || decision.Decision != "direct_repair" ||
		decision.Replayed {
		return fmt.Errorf("decision = %#v", decision)
	}
	replay, err := driver.DecideLoop(ctx, LoopDecisionInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		CheckpointID:          state.CheckpointID,
		ExpectedGraphRevision: state.GraphRevision,
		RequestID:             "orchestrator-decision-1",
		Decision:              "direct_repair",
	})
	if err != nil || !replay.Replayed || replay.Round != 1 {
		return fmt.Errorf("decision replay = %#v error=%v", replay, err)
	}
	if _, err := driver.DecideLoop(ctx, LoopDecisionInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		CheckpointID:          state.CheckpointID,
		ExpectedGraphRevision: state.GraphRevision,
		RequestID:             "orchestrator-decision-1",
		Decision:              "stop_for_manual",
	}); err == nil {
		return fmt.Errorf("conflicting decision replay was accepted")
	}
	after, found, err := driver.GetLoopState(ctx, fixture.WorkspaceID, issueID)
	if err != nil || !found {
		return fmt.Errorf("GetLoopState() after decision found=%v error=%w", found, err)
	}
	if after.CurrentRound != 1 || after.PendingGate != "" ||
		after.LastDecision != "direct_repair" {
		return fmt.Errorf("loop state after decision = %#v", after)
	}
	return nil
}

func runRoleDispatchUsesOverrideAndChainsArchitecture(
	ctx context.Context,
	driver Driver,
) error {
	fixture, issueID, snapshot, err := reachGoalReview(
		ctx, driver, "role-dispatch-override", "independent", "review-target",
	)
	if err != nil {
		return err
	}
	if err := driver.ConfigureOrchestratorProfile(ctx, OrchestratorProfile{
		WorkspaceID:   fixture.WorkspaceID,
		ExecutionMode: "multi_agent",
		MaxRounds:     2,
		GateMode:      "confirm_each_transition",
		Roles: map[string]OrchestratorRoleAssignment{
			"repair_planner":       {AgentTargetID: "local:codex", Model: "gpt-5.1"},
			"architecture_advisor": {AgentTargetID: "local:claude-code"},
		},
	}); err != nil {
		return fmt.Errorf("ConfigureOrchestratorProfile() error = %w", err)
	}
	prepared := snapshot.Reviews[0]
	if err := driver.RecoverReviewers(ctx, fixture.WorkspaceID, "role-owner"); err != nil {
		return fmt.Errorf("RecoverReviewers() error = %w", err)
	}
	_, turnID, found := driver.ReviewerCanonicalIdentity(prepared.ClientSubmitID)
	if !found || turnID == "" {
		return fmt.Errorf("canonical reviewer turn is unavailable")
	}
	if _, err := driver.SubmitReviewerVerdict(ctx, ReviewerVerdictInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		ReviewID:              prepared.ReviewID,
		ReviewSessionID:       prepared.SessionID,
		ReviewTurnID:          turnID,
		CheckpointID:          prepared.CheckpointID,
		ExpectedGraphRevision: snapshot.Execution.GraphRevision,
		RequestID:             "role-dispatch-verdict-1",
		Verdict:               "more_work_required",
		Summary:               "Repair the failing acceptance path.",
	}); err != nil {
		return fmt.Errorf("SubmitReviewerVerdict() error = %w", err)
	}
	state, found, err := driver.GetLoopState(ctx, fixture.WorkspaceID, issueID)
	if err != nil || !found || state.PendingGate != "review_verdict" {
		return fmt.Errorf("loop state = %#v found=%v error=%w", state, found, err)
	}
	decisionInput := LoopDecisionInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		CheckpointID:          state.CheckpointID,
		ExpectedGraphRevision: state.GraphRevision,
		RequestID:             "role-dispatch-decision-1",
		Decision:              "direct_repair",
	}
	for _, invalidTarget := range []string{"disabled-target", "missing-target"} {
		decisionInput.RoleTargetOverride = &OrchestratorRoleAssignment{AgentTargetID: invalidTarget}
		_, decisionErr := driver.DecideLoop(ctx, decisionInput)
		unchanged, found, err := driver.GetLoopState(ctx, fixture.WorkspaceID, issueID)
		if decisionErr == nil || err != nil || !found || unchanged != state {
			return fmt.Errorf("invalid override %q: decision error=%v, loop state=%#v (was %#v), read error=%v",
				invalidTarget, decisionErr, unchanged, state, err)
		}
		if launches := driver.RoleDispatchLaunches(); len(launches) != 0 {
			return fmt.Errorf("invalid override %q launched roles: %#v", invalidTarget, launches)
		}
	}
	// Reusing the request ID proves the rejected overrides did not admit a decision.
	decisionInput.RoleTargetOverride = &OrchestratorRoleAssignment{
		AgentTargetID: "local:antigravity", Model: "gemini-3",
		ReasoningEffort: "high",
	}
	decision, err := driver.DecideLoop(ctx, decisionInput)
	if err != nil {
		return fmt.Errorf("DecideLoop(repair) error = %w", err)
	}
	if decision.DispatchStatus != "dispatched" {
		return fmt.Errorf("repair dispatch status = %#v", decision)
	}
	launches := driver.RoleDispatchLaunches()
	if len(launches) != 1 {
		return fmt.Errorf("role launches = %#v", launches)
	}
	repair := launches[0]
	if repair.Role != "repair_planner" ||
		repair.AgentTargetID != "local:antigravity" ||
		repair.Model != "gemini-3" || repair.ReasoningEffort != "high" {
		return fmt.Errorf("override repair launch = %#v", repair)
	}
	if !strings.Contains(repair.Prompt, "my-to-tickets") ||
		!strings.Contains(repair.Prompt, issueID) {
		return fmt.Errorf("multi-agent repair prompt = %s", repair.Prompt)
	}

	archFixture, archIssueID, archSnapshot, err := reachGoalReview(
		ctx, driver, "role-dispatch-arch", "independent", "review-target",
	)
	if err != nil {
		return err
	}
	archPrepared := archSnapshot.Reviews[0]
	if err := driver.RecoverReviewers(ctx, archFixture.WorkspaceID, "role-owner-2"); err != nil {
		return fmt.Errorf("RecoverReviewers(arch) error = %w", err)
	}
	_, archTurnID, found := driver.ReviewerCanonicalIdentity(archPrepared.ClientSubmitID)
	if !found || archTurnID == "" {
		return fmt.Errorf("canonical reviewer turn is unavailable for architecture")
	}
	if _, err := driver.SubmitReviewerVerdict(ctx, ReviewerVerdictInput{
		WorkspaceID:           archFixture.WorkspaceID,
		IssueID:               archIssueID,
		ReviewID:              archPrepared.ReviewID,
		ReviewSessionID:       archPrepared.SessionID,
		ReviewTurnID:          archTurnID,
		CheckpointID:          archPrepared.CheckpointID,
		ExpectedGraphRevision: archSnapshot.Execution.GraphRevision,
		RequestID:             "role-dispatch-verdict-2",
		Verdict:               "inconclusive",
		Summary:               "Structure is unclear; decompose before repair.",
	}); err != nil {
		return fmt.Errorf("SubmitReviewerVerdict(arch) error = %w", err)
	}
	archState, found, err := driver.GetLoopState(ctx, archFixture.WorkspaceID, archIssueID)
	if err != nil || !found || archState.PendingGate != "review_verdict" {
		return fmt.Errorf("architecture loop state = %#v found=%v error=%w", archState, found, err)
	}
	if _, err := driver.DecideLoop(ctx, LoopDecisionInput{
		WorkspaceID:           archFixture.WorkspaceID,
		IssueID:               archIssueID,
		CheckpointID:          archState.CheckpointID,
		ExpectedGraphRevision: archState.GraphRevision,
		RequestID:             "role-dispatch-decision-2",
		Decision:              "architecture_then_repair",
	}); err != nil {
		return fmt.Errorf("DecideLoop(architecture) error = %w", err)
	}
	launches = driver.RoleDispatchLaunches()
	if len(launches) != 2 {
		return fmt.Errorf("role launches after architecture = %#v", launches)
	}
	advisor := launches[1]
	if advisor.Role != "architecture_advisor" || !advisor.ReadOnly ||
		advisor.AgentTargetID != "local:claude-code" {
		return fmt.Errorf("architecture launch = %#v", advisor)
	}
	if err := driver.SettleRoleDispatch(
		ctx, archFixture.WorkspaceID, advisor.SessionID, advisor.TurnID,
	); err != nil {
		return fmt.Errorf("SettleRoleDispatch(architecture) error = %w", err)
	}
	launches = driver.RoleDispatchLaunches()
	if len(launches) != 3 {
		return fmt.Errorf("role launches after chain = %#v", launches)
	}
	chained := launches[2]
	if chained.Role != "repair_planner" ||
		chained.ArchitectureSessionID != advisor.SessionID {
		return fmt.Errorf("chained repair launch = %#v", chained)
	}
	if err := driver.SettleRoleDispatch(
		ctx, archFixture.WorkspaceID, chained.SessionID, chained.TurnID,
	); err != nil {
		return fmt.Errorf("SettleRoleDispatch(repair) error = %w", err)
	}
	wakes, err := driver.ListWakes(ctx, archFixture.WorkspaceID, archIssueID)
	if err != nil {
		return fmt.Errorf("ListWakes() error = %w", err)
	}
	sawRepairWake := false
	for _, wake := range wakes {
		if wake.CheckpointID == archState.CheckpointID &&
			wake.TargetKind == "main" && wake.WakeSequence >= 2 {
			sawRepairWake = true
		}
	}
	if !sawRepairWake {
		return fmt.Errorf("no repair-settled main wake in %#v", wakes)
	}
	return nil
}

func runReviewVerdictRejectsStaleTargetBinding(
	ctx context.Context,
	driver Driver,
) error {
	fixture, issueID, snapshot, err := reachGoalReview(
		ctx, driver, "review-target-fence", "independent", "review-target",
	)
	if err != nil {
		return err
	}
	prepared := snapshot.Reviews[0]
	if err := driver.RecoverReviewers(ctx, fixture.WorkspaceID, "target-owner"); err != nil {
		return fmt.Errorf("RecoverReviewers() error = %w", err)
	}
	_, turnID, found := driver.ReviewerCanonicalIdentity(prepared.ClientSubmitID)
	if !found || turnID == "" {
		return fmt.Errorf("canonical reviewer turn is unavailable")
	}
	driver.SetReviewTargetBinding(
		"plan-revision-diverged", "baseline-diverged", "/worktrees/diverged",
	)
	if _, err := driver.SubmitReviewerVerdict(ctx, ReviewerVerdictInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		ReviewID:              prepared.ReviewID,
		ReviewSessionID:       prepared.SessionID,
		ReviewTurnID:          turnID,
		CheckpointID:          prepared.CheckpointID,
		ExpectedGraphRevision: snapshot.Execution.GraphRevision,
		RequestID:             "stale-target-verdict-1",
		Verdict:               "goal_satisfied",
		Summary:               "Stale target must be rejected.",
	}); err == nil {
		return fmt.Errorf("stale target binding verdict was accepted")
	}
	driver.SetReviewTargetBinding(
		"plan-revision-settled", "8d117dc", "/worktrees/conformance",
	)
	verdict, err := driver.SubmitReviewerVerdict(ctx, ReviewerVerdictInput{
		WorkspaceID:           fixture.WorkspaceID,
		IssueID:               issueID,
		ReviewID:              prepared.ReviewID,
		ReviewSessionID:       prepared.SessionID,
		ReviewTurnID:          turnID,
		CheckpointID:          prepared.CheckpointID,
		ExpectedGraphRevision: snapshot.Execution.GraphRevision,
		RequestID:             "stale-target-verdict-2",
		Verdict:               "more_work_required",
		Summary:               "Matching target is accepted.",
	})
	if err != nil {
		return fmt.Errorf("matching target verdict error = %w", err)
	}
	if verdict.Verdict != "more_work_required" {
		return fmt.Errorf("verdict = %#v", verdict)
	}
	state, found, err := driver.GetLoopState(ctx, fixture.WorkspaceID, issueID)
	if err != nil || !found || state.PendingGate != "review_verdict" {
		return fmt.Errorf("loop state = %#v found=%v error=%w", state, found, err)
	}
	return nil
}
