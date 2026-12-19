import type { AgentGUIComposerSettingOption } from "./agentGuiNodeTypes";

// Only session-routed catalog entries opt in. Other ACP provider::model
// identifiers retain their existing selection semantics.
export function modelProvider(
  value: string,
  options: readonly AgentGUIComposerSettingOption[]
): string {
  const routed = value.startsWith("cc-switch/");
  const label = options.find((option) => option.value === value)?.label;
  const source = label?.match(/\(([^()]+)\)\s*$/u)?.[1];
  if (routed) return source || value.split("::")[0] || value;
  // A legacy alias and the inherited default carry the same supplier label
  // as a route. Ignore unrelated annotations such as "(recommended)".
  return source &&
    options.some(
      (option) =>
        option.value.startsWith("cc-switch/") &&
        option.label.endsWith(" (" + source + ")")
    )
    ? source
    : "";
}
