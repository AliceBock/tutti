import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { TuttiModeOrchestratorPanel } from "./TuttiModeOrchestratorPanel";
import type { TuttiModeOrchestratorPanelLabels } from "./TuttiModeOrchestratorPanel";
import type { TuttiModeOrchestratorDraft } from "./tuttiModeOrchestratorPanelModel";
import type { TuttiModeLoopStateSnapshot } from "../workspaceWorkflowRuntime";

const labels: TuttiModeOrchestratorPanelLabels = {
  title: "Orchestrator",
  description: "Assign roles",
  roleLabel: {
    planner: "Planner",
    executor: "Executor",
    reviewer: "Reviewer",
    repair_planner: "Repair planner",
    architecture_advisor: "Architecture advisor"
  },
  agent: "Agent",
  model: "Model",
  reasoningEffort: "Reasoning effort",
  inherit: "Inherit",
  noAgents: "No agents",
  executionMode: "Execution",
  executionModeSingle: "Single agent",
  executionModeMulti: "Multi agent",
  maxLoopRounds: "Max rounds",
  gateMode: "Gate",
  gateModeConfirm: "Confirm each",
  gateModeAuto: "Auto until cap",
  save: "Save",
  saving: "Saving",
  saved: "Saved",
  invalidRounds: "Max rounds must be 1-10",
  modelWithoutTarget: "Model and effort require an Agent target",
  saveFailed: "Couldn't save",
  loopTitle: "Review loop",
  loopRound: (current, max) => `Round ${current}/${max}`,
  loopNoGate: "No decision pending",
  loopGateReview: "A repair decision is pending",
  loopGateCap: "Round cap reached",
  decideDirect: "Repair now",
  decideArchitecture: "Decompose first",
  decideStop: "Stop for manual",
  deciding: "Recording",
  dispatchDispatched: "Delegated session started",
  dispatchSkipped: "Repair stays in the source session",
  dispatchFailed: "Couldn't start the delegated session",
  overrideLabel: "Next step agent",
  loopDecisionFailed: "Couldn't record",
  loopUnavailable: "No execution yet"
};

function draft(): TuttiModeOrchestratorDraft {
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

function loopState(
  pendingGate: TuttiModeLoopStateSnapshot["pendingGate"]
): TuttiModeLoopStateSnapshot {
  return {
    checkpointId: "checkpoint-1",
    graphRevision: 3,
    currentRound: 2,
    maxRounds: 2,
    executionMode: "single_agent",
    gateMode: "confirm_each_transition",
    lastVerdict: "more_work_required",
    pendingGate,
    lastDecision: ""
  };
}

function renderPanel(overrides: {
  canSave?: boolean;
  deciding?: boolean;
  loop?: TuttiModeLoopStateSnapshot | null;
  onDecide?: (decision: string) => void;
  onSave?: () => void;
  loadAgentOptions?: (agentTargetId: string) => void;
  validationError?: "invalid_rounds" | "model_without_target" | null;
  saveError?: unknown;
  decisionError?: unknown;
  showLoopGate?: boolean;
}) {
  return render(
    <TuttiModeOrchestratorPanel
      assignmentCatalog={{
        agents: [
          { agentTargetId: "local:codex", label: "Codex" },
          { agentTargetId: "local:dsh", label: "DeepSeek" }
        ],
        optionsByAgentId: {},
        loadAgentOptions: overrides.loadAgentOptions ?? vi.fn()
      }}
      canSave={overrides.canSave ?? true}
      deciding={overrides.deciding ?? false}
      decisionError={overrides.decisionError ?? null}
      dispatchError=""
      dispatchStatus=""
      draft={draft()}
      labels={labels}
      loopState={overrides.loop ?? loopState("review_verdict")}
      onDecide={overrides.onDecide ?? vi.fn()}
      onExecutionModeChange={vi.fn()}
      onMaxLoopRoundsChange={vi.fn()}
      onOverrideChange={vi.fn()}
      onSave={overrides.onSave ?? vi.fn()}
      onUpdateRole={vi.fn()}
      overrideAgentTargetId=""
      overrideModel=""
      overrideReasoningEffort=""
      saveError={overrides.saveError ?? null}
      savedVersion={0}
      saving={false}
      showLoopGate={overrides.showLoopGate ?? true}
      validationError={overrides.validationError ?? null}
    />
  );
}

describe("TuttiModeOrchestratorPanel", () => {
  it("renders every delivery role and the loop round", () => {
    renderPanel({});
    expect(screen.getByText("Planner")).toBeTruthy();
    expect(screen.getByText("Architecture advisor")).toBeTruthy();
    expect(screen.getByText("Round 2/2")).toBeTruthy();
    expect(screen.getByText("A repair decision is pending")).toBeTruthy();
  });

  it("enables every decision while the round budget remains", () => {
    const onDecide = vi.fn();
    renderPanel({ onDecide });
    const direct = screen.getByTestId(
      "tutti-orchestrator-decide-direct_repair"
    ) as HTMLButtonElement;
    expect(direct.disabled).toBe(false);
    fireEvent.click(direct);
    expect(onDecide).toHaveBeenCalledWith("direct_repair");
  });

  it("only offers stop_for_manual after the cap is reached", () => {
    renderPanel({ loop: loopState("cap_reached") });
    const direct = screen.getByTestId(
      "tutti-orchestrator-decide-direct_repair"
    ) as HTMLButtonElement;
    const stop = screen.getByTestId(
      "tutti-orchestrator-decide-stop_for_manual"
    ) as HTMLButtonElement;
    expect(direct.disabled).toBe(true);
    expect(stop.disabled).toBe(false);
  });

  it("loads composer options for a hydrated role target", () => {
    const loadAgentOptions = vi.fn();
    renderPanel({ loadAgentOptions });
    expect(loadAgentOptions).toHaveBeenCalledWith("local:codex");
  });

  it("renders distinct validation, save, and decision errors", () => {
    const { rerender } = renderPanel({
      validationError: "invalid_rounds"
    });
    expect(screen.getByText(labels.invalidRounds)).toBeTruthy();

    rerender(
      <TuttiModeOrchestratorPanel
        assignmentCatalog={{
          agents: [],
          optionsByAgentId: {},
          loadAgentOptions: vi.fn()
        }}
        canSave={false}
        deciding={false}
        decisionError={null}
        dispatchError=""
        dispatchStatus=""
        draft={draft()}
        labels={labels}
        loopState={loopState("review_verdict")}
        onDecide={vi.fn()}
        onExecutionModeChange={vi.fn()}
        onMaxLoopRoundsChange={vi.fn()}
        onOverrideChange={vi.fn()}
        onSave={vi.fn()}
        onUpdateRole={vi.fn()}
        overrideAgentTargetId=""
        overrideModel=""
        overrideReasoningEffort=""
        saveError={new Error("save failed")}
        savedVersion={0}
        saving={false}
        showLoopGate={true}
        validationError={null}
      />
    );
    expect(screen.getByText(labels.saveFailed)).toBeTruthy();
    expect(screen.queryByText(labels.loopDecisionFailed)).toBeNull();

    rerender(
      <TuttiModeOrchestratorPanel
        assignmentCatalog={{
          agents: [],
          optionsByAgentId: {},
          loadAgentOptions: vi.fn()
        }}
        canSave={false}
        deciding={false}
        decisionError={new Error("decision failed")}
        dispatchError=""
        dispatchStatus=""
        draft={draft()}
        labels={labels}
        loopState={loopState("review_verdict")}
        onDecide={vi.fn()}
        onExecutionModeChange={vi.fn()}
        onMaxLoopRoundsChange={vi.fn()}
        onOverrideChange={vi.fn()}
        onSave={vi.fn()}
        onUpdateRole={vi.fn()}
        overrideAgentTargetId=""
        overrideModel=""
        overrideReasoningEffort=""
        saveError={null}
        savedVersion={0}
        saving={false}
        showLoopGate={true}
        validationError={null}
      />
    );
    expect(screen.getByText(labels.loopDecisionFailed)).toBeTruthy();
  });

  it("renders a distinct model-without-target validation message", () => {
    renderPanel({ validationError: "model_without_target" });
    expect(screen.getByText(labels.modelWithoutTarget)).toBeTruthy();
    expect(screen.queryByText(labels.invalidRounds)).toBeNull();
  });

  it("hides the loop gate before execution starts", () => {
    renderPanel({ showLoopGate: false });
    expect(screen.queryByTestId("tutti-orchestrator-loop")).toBeNull();
    expect(screen.getByTestId("tutti-orchestrator-panel")).toBeTruthy();
  });

  it("saves through the provided action", () => {
    const onSave = vi.fn();
    renderPanel({ onSave });
    fireEvent.click(screen.getByTestId("tutti-orchestrator-save"));
    expect(onSave).toHaveBeenCalledTimes(1);
  });
});
