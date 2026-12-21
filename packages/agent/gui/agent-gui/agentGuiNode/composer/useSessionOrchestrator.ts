import { useEngineSelector } from "../../../shared/engine/useEngineSelector";
import { createContext, useMemo } from "react";
import type { AgentGUIRuntime } from "../../../agentActivityRuntime";
import type { AgentGUIAgentTarget } from "../../../types";
import type {
  AgentComposerSubmitOptions,
  AgentComposerProps
} from "./AgentComposer.types";
import {
  sessionRoles,
  type RoleBinding,
  type SessionOrchestrator
} from "../model/sessionOrchestrator";

function storageKey(workspace: string, target: string, scope: string) {
  return "tutti:orchestrator:v1:" + JSON.stringify([workspace, target, scope]);
}
const changeEvent = "tutti:orchestrator-change";
function subscribe(listener: () => void) {
  window.addEventListener(changeEvent, listener);
  window.addEventListener("storage", listener);
  return () => {
    window.removeEventListener(changeEvent, listener);
    window.removeEventListener("storage", listener);
  };
}
function read(key: string) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}
function parse(value: string | null): SessionOrchestrator | null {
  try {
    const parsed = JSON.parse(value ?? "null");
    return sessionRoles.every((role) => {
      const binding = parsed?.[role];
      return (
        typeof binding?.agentTargetId === "string" &&
        binding.agentTargetId &&
        typeof binding.model === "string" &&
        typeof binding.reasoningEffort === "string"
      );
    })
      ? parsed
      : null;
  } catch {
    return null;
  }
}
function write(key: string, profile: SessionOrchestrator | null) {
  try {
    if (profile) window.localStorage.setItem(key, JSON.stringify(profile));
    else window.localStorage.removeItem(key);
    window.dispatchEvent(new Event(changeEvent));
    return true;
  } catch {
    return false;
  }
}

export function bindNewOrchestratorSession(
  workspace: string,
  target: string,
  session: string,
  profile: SessionOrchestrator
) {
  if (write(storageKey(workspace, target, session), profile)) {
    write(storageKey(workspace, target, "home"), null);
  }
}

export function exactTarget(target: AgentGUIAgentTarget) {
  return target.agentTargetId?.trim() || target.targetId;
}

export function useSessionOrchestrator(
  props: Pick<
    AgentComposerProps,
    | "workspaceId"
    | "agentSessionId"
    | "selectedAgentTarget"
    | "composerSettings"
    | "sessionOrchestratorEnabled"
    | "tuttiModeActive"
    | "agentTargets"
    | "workspacePath"
  >,
  runtime: AgentGUIRuntime | null | undefined
) {
  const {
    workspaceId,
    agentSessionId,
    selectedAgentTarget,
    composerSettings: settings
  } = props;
  const targetId = selectedAgentTarget ? exactTarget(selectedAgentTarget) : "";
  const key = storageKey(workspaceId, targetId, agentSessionId || "home");
  const saved = storageKey(workspaceId, targetId, "preset");
  const available = !!(
    runtime &&
    targetId &&
    props.sessionOrchestratorEnabled &&
    !props.tuttiModeActive
  );
  const store = useMemo(
    () => ({ subscribe, getSnapshot: () => (available ? read(key) : null) }),
    [available, key]
  );
  const active = useEngineSelector(store, parse);
  if (!available || !selectedAgentTarget || !runtime) return null;
  const base: RoleBinding = {
    agentTargetId: targetId,
    model:
      (settings.selectedModelValue === "default"
        ? settings.effectiveModelValue
        : settings.selectedModelValue) ||
      settings.effectiveModelValue ||
      settings.draftSettings.model ||
      "",
    reasoningEffort: settings.supportsReasoningEffort
      ? settings.selectedReasoningEffortValue ||
        settings.draftSettings.reasoningEffort ||
        ""
      : ""
  };
  const targets = new Map<string, AgentGUIAgentTarget>();
  for (const target of [...(props.agentTargets ?? []), selectedAgentTarget]) {
    if (!target.disabled && exactTarget(target))
      targets.set(exactTarget(target), target);
  }
  const defaults = { planner: base, executor: base, reviewer: base };
  return {
    key,
    targetId,
    active,
    withAssignment: (options: AgentComposerSubmitOptions | undefined) =>
      active
        ? { ...options, orchestrator: { profile: active, targetId } }
        : options,
    targets,
    defaults,
    preset: () => active ?? parse(read(saved)) ?? defaults,
    load: (target: AgentGUIAgentTarget, model: string) =>
      runtime.getComposerOptions({
        workspaceId,
        provider: target.provider,
        agentTargetId: exactTarget(target),
        cwd: settings.selectedProjectPath || props.workspacePath,
        section: "core",
        previewOnly: true,
        waitForFreshModelCatalog: true,
        settings: model ? { model } : {}
      }),
    select: (profile: SessionOrchestrator | null) => {
      if (!write(key, profile)) return false;
      if (profile) write(saved, profile);
      return true;
    }
  };
}
export type OrchestratorController = NonNullable<
  ReturnType<typeof useSessionOrchestrator>
>;
export const OrchestratorContext = createContext<OrchestratorController | null>(
  null
);
