import { describe, expect, it } from "vitest";
import {
  cloneOrchestratorProfile,
  orchestratorGateDecisionAvailability,
  orchestratorProfilesEqual,
  setOrchestratorExecutionMode,
  updateOrchestratorRole,
  validateOrchestratorDraft
} from "./tuttiModeOrchestratorPanelModel";
import type { TuttiModeOrchestratorProfile } from "../workspaceWorkflowRuntime";

function profile(): TuttiModeOrchestratorProfile {
  return {
    executionMode: "single_agent",
    maxLoopRounds: 2,
    gateMode: "confirm_each_transition",
    roles: {
      reviewer: {
        agentTargetId: "local:codex",
        model: "gpt-5.1",
        reasoningEffort: "high"
      }
    }
  };
}

describe("tuttiModeOrchestratorPanelModel", () => {
  it("clones roles without sharing assignments", () => {
    const original = profile();
    const draft = cloneOrchestratorProfile(original);
    expect(draft).toEqual(original);
    expect(draft.roles.reviewer).not.toBe(original.roles.reviewer);
  });

  it("trims values and drops overrides when the target clears", () => {
    let draft = cloneOrchestratorProfile(profile());
    draft = updateOrchestratorRole(draft, "planner", {
      agentTargetId: " local:dsh ",
      model: " v4 "
    });
    expect(draft.roles.planner).toEqual({
      agentTargetId: "local:dsh",
      model: "v4",
      reasoningEffort: ""
    });
    draft = updateOrchestratorRole(draft, "planner", { agentTargetId: "" });
    expect(draft.roles.planner).toBeUndefined();
  });

  it("rejects out-of-range rounds", () => {
    const draft = cloneOrchestratorProfile(profile());
    expect(validateOrchestratorDraft({ ...draft, maxLoopRounds: 0 })).toBe(
      "invalid_rounds"
    );
    expect(validateOrchestratorDraft({ ...draft, maxLoopRounds: 11 })).toBe(
      "invalid_rounds"
    );
    expect(validateOrchestratorDraft({ ...draft, maxLoopRounds: 3 })).toBeNull();
  });

  it("updates execution mode immutably", () => {
    const draft = cloneOrchestratorProfile(profile());
    const next = setOrchestratorExecutionMode(draft, "multi_agent");
    expect(next.executionMode).toBe("multi_agent");
    expect(draft.executionMode).toBe("single_agent");
  });

  it("compares every role and control", () => {
    const left = profile();
    const right = profile();
    expect(orchestratorProfilesEqual(left, right)).toBe(true);
    const reviewer = right.roles.reviewer;
    if (!reviewer) throw new Error("fixture is missing the reviewer role");
    right.roles.reviewer = { ...reviewer, model: "gpt-5.2" };
    expect(orchestratorProfilesEqual(left, right)).toBe(false);
  });

  it("mirrors the daemon cap and fence policy", () => {
    expect(
      orchestratorGateDecisionAvailability(null).every((item) => !item.enabled)
    ).toBe(true);

    const open = orchestratorGateDecisionAvailability({
      checkpointId: "checkpoint-1",
      graphRevision: 2,
      currentRound: 0,
      maxRounds: 2,
      executionMode: "single_agent",
      gateMode: "confirm_each_transition",
      lastVerdict: "more_work_required",
      pendingGate: "review_verdict",
      lastDecision: ""
    });
    expect(open.every((item) => item.enabled)).toBe(true);

    const capped = orchestratorGateDecisionAvailability({
      checkpointId: "checkpoint-1",
      graphRevision: 2,
      currentRound: 2,
      maxRounds: 2,
      executionMode: "single_agent",
      gateMode: "confirm_each_transition",
      lastVerdict: "more_work_required",
      pendingGate: "cap_reached",
      lastDecision: ""
    });
    expect(capped.filter((item) => item.enabled).map((item) => item.decision)).toEqual(
      ["stop_for_manual"]
    );

    const stale = orchestratorGateDecisionAvailability({
      checkpointId: "",
      graphRevision: 0,
      currentRound: 0,
      maxRounds: 2,
      executionMode: "single_agent",
      gateMode: "confirm_each_transition",
      lastVerdict: "more_work_required",
      pendingGate: "review_verdict",
      lastDecision: ""
    });
    expect(stale.every((item) => item.reason === "stale_target")).toBe(true);
  });
});

  it("resets model and effort when the role target changes", () => {
    let draft = cloneOrchestratorProfile(profile());
    draft = updateOrchestratorRole(draft, "reviewer", {
      agentTargetId: "local:dsh"
    });
    expect(draft.roles.reviewer).toEqual({
      agentTargetId: "local:dsh",
      model: "",
      reasoningEffort: ""
    });
    draft = updateOrchestratorRole(draft, "reviewer", {
      agentTargetId: "local:claude-code",
      model: "sonnet",
      reasoningEffort: "high"
    });
    expect(draft.roles.reviewer).toEqual({
      agentTargetId: "local:claude-code",
      model: "sonnet",
      reasoningEffort: "high"
    });
  });
