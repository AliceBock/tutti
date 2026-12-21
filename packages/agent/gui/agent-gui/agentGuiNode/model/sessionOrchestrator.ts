import type { AgentActivityComposerOptions } from "@tutti-os/agent-activity-core";
import type { AgentPromptContentBlock } from "../../../shared/contracts/dto";
import type { AgentComposerSubmitOptions } from "../composer/AgentComposer.types";
import { agentPromptContentDisplayText } from "./agentComposerDraft";

export const sessionRoles = ["planner", "executor", "reviewer"] as const;
export type SessionRole = (typeof sessionRoles)[number];
export type RoleBinding = {
  agentTargetId: string;
  model: string;
  reasoningEffort: string;
};
export type SessionOrchestrator = Record<SessionRole, RoleBinding>;

type Catalog = Pick<
  AgentActivityComposerOptions,
  | "models"
  | "reasoningEfforts"
  | "reasoningOptionsByModel"
  | "effectiveSettings"
  | "effectiveModel"
>;

export function roleChoices(options: Catalog, requestedModel: string) {
  const models = options.models.filter((item) => !item.requested && item.value);
  const effective =
    options.effectiveModel || options.effectiveSettings?.model || "";
  const model =
    requestedModel ||
    (models.some((item) => item.value === effective) ? effective : "");
  const scoped = options.reasoningOptionsByModel?.[model];
  const efforts = (
    scoped?.options ??
    (options.reasoningOptionsByModel &&
    Object.keys(options.reasoningOptionsByModel).length
      ? []
      : options.reasoningEfforts)
  ).filter((item) => !item.requested && item.value);
  const defaultEffort =
    [
      model === effective ? options.effectiveSettings?.reasoningEffort : null,
      scoped?.defaultValue
    ].find((value) => efforts.some((item) => item.value === value)) || "";
  return { models, model, efforts, defaultEffort };
}

// Opaque identifiers are data. Only emit a command fragment for shell-safe atoms.
function bindingArgs(binding: RoleBinding) {
  const args = ["--agent-id", binding.agentTargetId];
  if (binding.model) args.push("--model", binding.model);
  if (binding.reasoningEffort)
    args.push("--reasoning-effort", binding.reasoningEffort);
  return args.every((arg) => /^[a-zA-Z0-9:._/@+-]+$/.test(arg))
    ? args.join(" ")
    : JSON.stringify(args);
}

function turnInstruction(profile: SessionOrchestrator, localPlanner: boolean) {
  return [
    "Tutti Orchestrator (this turn only). Infer intent from the user's words and context, including negation. Discuss/plan by default. Explicit user model or Agent choices override these assignments for this turn.",
    localPlanner
      ? "Plan: you."
      : "Plan: delegate discussion and planning to " +
        bindingArgs(profile.planner) +
        ".",
    "Execute (implement/change code): " + bindingArgs(profile.executor) + ".",
    "Review (independent, read only): " + bindingArgs(profile.reviewer) + ".",
    "For each requested delegated phase, actually use the host Tutti CLI (tutti-dev or tutti) agent start with the exact arguments above, --prompt and --json. Pass only the necessary context, task and constraints. Do not use a native subagent or implement/review in its place. Use agent wait --session-id <id> --json, check the result and report the session and model. If unavailable, report the blocker without substituting. Do not launch unrequested phases."
  ].join("\n");
}

export function prepareOrchestratedPrompt(
  content: AgentPromptContentBlock[],
  displayPrompt: string | undefined,
  options: AgentComposerSubmitOptions | undefined
) {
  const intent = options?.orchestrator;
  if (
    !intent ||
    options.tuttiMode?.active ||
    !agentPromptContentDisplayText(content) ||
    (content[0]?.type === "text" &&
      content[0].text?.trimStart().startsWith("/"))
  ) {
    return { content, displayPrompt, options };
  }
  const { profile, targetId } = intent;
  const planner = profile.planner;
  const localPlanner = planner.agentTargetId === targetId;
  const patch = localPlanner
    ? {
        ...(planner.model ? { model: planner.model } : {}),
        ...(planner.reasoningEffort
          ? { reasoningEffort: planner.reasoningEffort }
          : {})
      }
    : {};
  const instruction: AgentPromptContentBlock = {
    type: "text",
    text: "\n\n" + turnInstruction(profile, localPlanner)
  };
  return {
    content: [...content, instruction],
    displayPrompt: displayPrompt || agentPromptContentDisplayText(content),
    options: Object.keys(patch).length
      ? {
          ...options,
          requiredSettingsPatch: { ...options.requiredSettingsPatch, ...patch }
        }
      : options
  };
}
