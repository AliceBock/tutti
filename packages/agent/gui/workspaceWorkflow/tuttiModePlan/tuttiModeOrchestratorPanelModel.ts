import type {
  TuttiModeLoopDecision,
  TuttiModeLoopStateSnapshot,
  TuttiModeOrchestratorAssignment,
  TuttiModeOrchestratorGateMode,
  TuttiModeOrchestratorProfile,
  TuttiModeOrchestratorRole
} from "../workspaceWorkflowRuntime";

export const TUTTI_MODE_ORCHESTRATOR_ROLES: readonly TuttiModeOrchestratorRole[] =
  ["planner", "executor", "reviewer", "repair_planner", "architecture_advisor"];

export const TUTTI_MODE_ORCHESTRATOR_MIN_ROUNDS = 1;
export const TUTTI_MODE_ORCHESTRATOR_MAX_ROUNDS = 10;

const ASSIGNMENT_FIELDS = ["model", "reasoningEffort"] as const;

export type TuttiModeOrchestratorDraft = TuttiModeOrchestratorProfile;

export type TuttiModeOrchestratorGateDecisionAvailability = {
  decision: TuttiModeLoopDecision;
  enabled: boolean;
  reason: string | null;
};

export function cloneOrchestratorProfile(
  profile: TuttiModeOrchestratorProfile
): TuttiModeOrchestratorDraft {
  const roles: TuttiModeOrchestratorDraft["roles"] = {};
  for (const role of TUTTI_MODE_ORCHESTRATOR_ROLES) {
    const assignment = profile.roles[role];
    if (assignment) {
      roles[role] = { ...assignment };
    }
  }
  return {
    executionMode: profile.executionMode,
    maxLoopRounds: profile.maxLoopRounds,
    gateMode: profile.gateMode,
    roles
  };
}

/**
 * Applies one role patch. A cleared target drops the model and effort so an
 * unassigned role can never keep an orphaned override.
 */
export function updateOrchestratorRole(
  draft: TuttiModeOrchestratorDraft,
  role: TuttiModeOrchestratorRole,
  patch: Partial<TuttiModeOrchestratorAssignment>
): TuttiModeOrchestratorDraft {
  const current = draft.roles[role] ?? {
    agentTargetId: "",
    model: "",
    reasoningEffort: ""
  };
  const agentTargetId =
    patch.agentTargetId !== undefined
      ? patch.agentTargetId.trim()
      : current.agentTargetId;
  const targetChanged = agentTargetId !== current.agentTargetId;
  const next: TuttiModeOrchestratorAssignment = {
    agentTargetId,
    model: targetChanged
      ? (patch.model?.trim() ?? "")
      : (patch.model?.trim() ?? current.model),
    reasoningEffort: targetChanged
      ? (patch.reasoningEffort?.trim() ?? "")
      : (patch.reasoningEffort?.trim() ?? current.reasoningEffort)
  };
  if (!next.agentTargetId) {
    next.model = "";
    next.reasoningEffort = "";
  }
  const roles = { ...draft.roles };
  if (!next.agentTargetId) {
    delete roles[role];
  } else {
    roles[role] = next;
  }
  return { ...draft, roles };
}

export function setOrchestratorExecutionMode(
  draft: TuttiModeOrchestratorDraft,
  executionMode: TuttiModeOrchestratorDraft["executionMode"]
): TuttiModeOrchestratorDraft {
  return { ...draft, executionMode };
}

export function setOrchestratorGateMode(
  draft: TuttiModeOrchestratorDraft,
  gateMode: TuttiModeOrchestratorGateMode
): TuttiModeOrchestratorDraft {
  return { ...draft, gateMode };
}

/** Returns an error message key suffix, or null when the draft is valid. */
export function validateOrchestratorDraft(
  draft: TuttiModeOrchestratorDraft
): "invalid_rounds" | "model_without_target" | null {
  if (
    !Number.isInteger(draft.maxLoopRounds) ||
    draft.maxLoopRounds < TUTTI_MODE_ORCHESTRATOR_MIN_ROUNDS ||
    draft.maxLoopRounds > TUTTI_MODE_ORCHESTRATOR_MAX_ROUNDS
  ) {
    return "invalid_rounds";
  }
  for (const role of TUTTI_MODE_ORCHESTRATOR_ROLES) {
    const assignment = draft.roles[role];
    if (!assignment) continue;
    for (const field of ASSIGNMENT_FIELDS) {
      if (assignment[field] && !assignment.agentTargetId) {
        return "model_without_target";
      }
    }
  }
  return null;
}

export function orchestratorProfilesEqual(
  left: TuttiModeOrchestratorProfile,
  right: TuttiModeOrchestratorProfile
): boolean {
  if (
    left.executionMode !== right.executionMode ||
    left.maxLoopRounds !== right.maxLoopRounds ||
    left.gateMode !== right.gateMode
  ) {
    return false;
  }
  for (const role of TUTTI_MODE_ORCHESTRATOR_ROLES) {
    const leftAssignment = left.roles[role];
    const rightAssignment = right.roles[role];
    if (!leftAssignment || !rightAssignment) {
      if (leftAssignment !== rightAssignment) return false;
      continue;
    }
    if (
      leftAssignment.agentTargetId !== rightAssignment.agentTargetId ||
      leftAssignment.model !== rightAssignment.model ||
      leftAssignment.reasoningEffort !== rightAssignment.reasoningEffort
    ) {
      return false;
    }
  }
  return true;
}

/**
 * Mirrors the daemon gate policy so the UI never offers a decision the daemon
 * must reject: a cap-reached gate accepts only stop_for_manual, and a decision
 * requires a fenced checkpoint plus graph revision.
 */
export function orchestratorGateDecisionAvailability(
  state: TuttiModeLoopStateSnapshot | null
): TuttiModeOrchestratorGateDecisionAvailability[] {
  const decisions: TuttiModeLoopDecision[] = [
    "direct_repair",
    "architecture_then_repair",
    "stop_for_manual"
  ];
  if (!state) {
    return decisions.map((decision) => ({
      decision,
      enabled: false,
      reason: "no_gate"
    }));
  }
  if (!state.pendingGate) {
    return decisions.map((decision) => ({
      decision,
      enabled: false,
      reason: "no_gate"
    }));
  }
  if (state.pendingGate === "cap_reached") {
    return decisions.map((decision) => ({
      decision,
      enabled: decision === "stop_for_manual",
      reason: decision === "stop_for_manual" ? null : "cap_reached"
    }));
  }
  if (!state.checkpointId || state.graphRevision < 1) {
    return decisions.map((decision) => ({
      decision,
      enabled: false,
      reason: "stale_target"
    }));
  }
  return decisions.map((decision) => ({
    decision,
    enabled: true,
    reason: null
  }));
}
