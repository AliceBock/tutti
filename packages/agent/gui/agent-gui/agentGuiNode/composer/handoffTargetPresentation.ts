import type { AgentGUIAgentTarget } from "../../../types";

export interface HandoffTargetOwnershipLabels {
  self: string;
  shared: string;
}

export function filterAgentHandoffTargets(
  targets: readonly AgentGUIAgentTarget[],
  source: Pick<AgentGUIAgentTarget, "targetId" | "agentTargetId"> | null,
  includeSourceAgent = false
): AgentGUIAgentTarget[] {
  const sourceAgentTargetId = source?.agentTargetId ?? source?.targetId;
  return targets.filter(
    (target) =>
      target.disabled !== true &&
      (includeSourceAgent ||
        (target.targetId !== source?.targetId &&
          (target.agentTargetId ?? target.targetId) !== sourceAgentTargetId))
  );
}

export function resolveHandoffTargetOwnershipLabel(
  target: Pick<AgentGUIAgentTarget, "ownerLabel" | "ownership">,
  labels: HandoffTargetOwnershipLabels
): string | null {
  const ownerLabel = target.ownerLabel?.trim() ?? "";
  if (target.ownership === "self") {
    return labels.self;
  }
  if (target.ownership === "shared") {
    return ownerLabel ? `${ownerLabel} · ${labels.shared}` : labels.shared;
  }
  return null;
}
