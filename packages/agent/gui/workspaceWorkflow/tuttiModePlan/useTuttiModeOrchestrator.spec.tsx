import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import {
  TuttiModePlanReviewRuntimeProvider,
  type TuttiModeLoopStateSnapshot,
  type TuttiModeOrchestratorProfile,
  type TuttiModePlanReviewRuntime,
  type TuttiPlanIssueSource
} from "../workspaceWorkflowRuntime";
import { useTuttiModeOrchestrator } from "./useTuttiModeOrchestrator";

function profile(): TuttiModeOrchestratorProfile {
  return {
    executionMode: "multi_agent",
    maxLoopRounds: 2,
    gateMode: "confirm_each_transition",
    roles: {
      repair_planner: { agentTargetId: "local:codex", model: "", reasoningEffort: "" }
    }
  };
}

function loopState(
  pendingGate: TuttiModeLoopStateSnapshot["pendingGate"]
): TuttiModeLoopStateSnapshot {
  return {
    checkpointId: "checkpoint-1",
    graphRevision: 4,
    currentRound: 1,
    maxRounds: 2,
    executionMode: "multi_agent",
    gateMode: "confirm_each_transition",
    lastVerdict: "more_work_required",
    pendingGate,
    lastDecision: ""
  };
}

interface Harness {
  decideLoop: ReturnType<typeof vi.fn>;
  emitIssueUpdate: (issueId: string) => void;
  emitWorkflowUpdate: () => void;
  getLoopState: ReturnType<typeof vi.fn>;
  runtime: TuttiModePlanReviewRuntime;
  setLoopState: (state: TuttiModeLoopStateSnapshot | null) => void;
}

function createHarness(): Harness {
  let loop: TuttiModeLoopStateSnapshot | null = null;
  let issueListener: ((update: { issueId: string }) => void) | null = null;
  let workflowListener: ((update: { kind: string }) => void) | null = null;
  const decideLoop = vi.fn(async () => ({
    dispatchId: "dispatch-1",
    dispatchStatus: "dispatched",
    dispatchError: ""
  }));
  const getLoopState = vi.fn(async () => loop);
  const planIssues: TuttiPlanIssueSource = {
    async getSessionPlanIssue() {
      return null;
    },
    subscribeIssueUpdates(_workspaceId, listener) {
      issueListener = listener;
      return () => {
        issueListener = null;
      };
    },
    async cancelExecution() {},
    async resolveTaskSession() {
      return null;
    }
  };
  const runtime: TuttiModePlanReviewRuntime = {
    async listPending() {
      return [];
    },
    async decide() {},
    subscribe(_workspaceId, listener) {
      workflowListener = listener as (update: { kind: string }) => void;
      return () => {
        workflowListener = null;
      };
    },
    orchestrator: {
      async getProfile() {
        return profile();
      },
      async putProfile({ profile: next }) {
        return next;
      },
      getLoopState,
      decideLoop
    },
    planIssues
  };
  return {
    decideLoop,
    getLoopState,
    runtime,
    setLoopState: (state) => {
      loop = state;
    },
    emitIssueUpdate: (issueId) => issueListener?.({ issueId }),
    emitWorkflowUpdate: () =>
      workflowListener?.({ kind: "workflow_updated" })
  };
}

function wrapper(runtime: TuttiModePlanReviewRuntime) {
  return ({ children }: { children: ReactNode }) => (
    <TuttiModePlanReviewRuntimeProvider runtime={runtime}>
      {children}
    </TuttiModePlanReviewRuntimeProvider>
  );
}

describe("useTuttiModeOrchestrator", () => {
  it("submits the current per-step override with the loop decision", async () => {
    const harness = createHarness();
    harness.setLoopState(loopState("review_verdict"));
    const { result } = renderHook(
      () =>
        useTuttiModeOrchestrator({
          issueId: "issue-1",
          workspaceId: "workspace-1"
        }),
      { wrapper: wrapper(harness.runtime) }
    );
    await waitFor(() => expect(result.current.loopState?.pendingGate).toBe("review_verdict"));

    act(() => {
      result.current.setRoleTargetOverride({
        agentTargetId: "local:antigravity",
        model: "gemini-3",
        reasoningEffort: "high"
      });
    });
    await waitFor(() =>
      expect(result.current.overrideAgentTargetId).toBe("local:antigravity")
    );
    await act(async () => {
      await result.current.decide("direct_repair");
    });

    expect(harness.decideLoop).toHaveBeenCalledWith(
      expect.objectContaining({
        checkpointId: "checkpoint-1",
        decision: "direct_repair",
        expectedGraphRevision: 4,
        roleTargetOverride: {
          agentTargetId: "local:antigravity",
          model: "gemini-3",
          reasoningEffort: "high"
        },
        workspaceId: "workspace-1"
      })
    );
  });

  it("refreshes the loop state when a workflow update arrives", async () => {
    const harness = createHarness();
    harness.setLoopState(null);
    const { result } = renderHook(
      () =>
        useTuttiModeOrchestrator({
          issueId: "issue-1",
          workspaceId: "workspace-1"
        }),
      { wrapper: wrapper(harness.runtime) }
    );
    await waitFor(() => expect(result.current.loopState).toBeNull());

    harness.setLoopState(loopState("review_verdict"));
    act(() => {
      harness.emitWorkflowUpdate();
    });

    await waitFor(() =>
      expect(result.current.loopState?.pendingGate).toBe("review_verdict")
    );
    expect(harness.getLoopState).toHaveBeenCalledWith({
      workspaceId: "workspace-1",
      issueId: "issue-1"
    });
  });

  it("refreshes the loop state for the matching issue update", async () => {
    const harness = createHarness();
    harness.setLoopState(null);
    const { result } = renderHook(
      () =>
        useTuttiModeOrchestrator({
          issueId: "issue-1",
          workspaceId: "workspace-1"
        }),
      { wrapper: wrapper(harness.runtime) }
    );
    await waitFor(() => expect(result.current.loopState).toBeNull());

    harness.setLoopState(loopState("cap_reached"));
    act(() => {
      harness.emitIssueUpdate("other-issue");
    });
    expect(result.current.loopState).toBeNull();
    act(() => {
      harness.emitIssueUpdate("issue-1");
    });
    await waitFor(() =>
      expect(result.current.loopState?.pendingGate).toBe("cap_reached")
    );
  });

  it("keeps save and decision errors separate", async () => {
    const harness = createHarness();
    harness.setLoopState(loopState("review_verdict"));
    harness.runtime.orchestrator!.decideLoop = vi.fn(async () => {
      throw new Error("decision failed");
    });
    const { result } = renderHook(
      () =>
        useTuttiModeOrchestrator({
          issueId: "issue-1",
          workspaceId: "workspace-1"
        }),
      { wrapper: wrapper(harness.runtime) }
    );
    await waitFor(() => expect(result.current.loopState).not.toBeNull());
    await act(async () => {
      await result.current.decide("direct_repair");
    });
    await waitFor(() => expect(result.current.decisionError).not.toBeNull());
    expect(result.current.saveError).toBeNull();
  });
});
