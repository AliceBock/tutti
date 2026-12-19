import { translate } from "../../../i18n/runtime";
import type { AgentGUIComposerSettingOption } from "./agentGuiNodeTypes";

export interface ModelDisplayLabel {
  label: string;
  /** The full label retains the endpoint for hover and search. */
  modelSource?: { name: string; model: string };
}

export function formatModelDisplayLabel(label: string): string {
  const trimmed = label.trim();
  if (!trimmed) {
    return label;
  }
  const capitalized = trimmed.replace(
    /(^|[^A-Za-z0-9])([A-Za-z])/g,
    (_match, prefix: string, letter: string) =>
      `${prefix}${letter.toUpperCase()}`
  );
  return capitalized.replace(/gpt/gi, "GPT");
}

export function shortModelDisplayLabel(label: string): string {
  const formatted = formatModelDisplayLabel(label.replace(/\([^)]*\)/g, ""));
  const family = formatted.trim().split(/\s+/)[0];
  switch (family?.toLowerCase()) {
    case "default":
    case "opus":
    case "sonnet":
    case "haiku":
      return family;
    default:
      return formatted.trim() || label;
  }
}

const trailingSourcePattern = /^(.*?)\s*\(([^()]*)\)\s*$/u;

// Model catalogs can qualify option values as `provider::model` or append an
// endpoint host such as `(api.deepseek.com)` to the label. Keep that source
// suffix in the rendered label so identically named models from different
// providers remain distinguishable in the picker, trigger, and search results.
export function modelOptionDisplayLabel(
  option: Pick<AgentGUIComposerSettingOption, "label" | "value">,
  defaultLabel?: string
): ModelDisplayLabel {
  const providerSeparator = option.value.indexOf("::");
  const providerFallback =
    providerSeparator > 0
      ? option.value.slice(0, providerSeparator).trim()
      : "";
  const trailingSource = option.label.match(trailingSourcePattern);
  const trailingSourceText = trailingSource?.[2]?.trim() ?? "";
  const keepTrailingSource =
    providerSeparator > 0 || isModelSourceQualifier(trailingSourceText);
  if (!keepTrailingSource) {
    const name = shortModelDisplayLabel(option.label);
    return { label: defaultLabel ? `${defaultLabel} (${name})` : name };
  }
  const rawModelLabel = trailingSource?.[1] ?? option.label;
  const source = trailingSourceText || providerFallback;
  const qualifiedPrefix = `${providerFallback}::`;
  const modelLabel =
    providerFallback && rawModelLabel.startsWith(qualifiedPrefix)
      ? rawModelLabel.slice(qualifiedPrefix.length)
      : rawModelLabel;
  const formattedModelLabel = shortModelDisplayLabel(modelLabel);
  const model = defaultLabel
    ? `${defaultLabel} (${formattedModelLabel})`
    : formattedModelLabel;
  const label = defaultLabel
    ? `${defaultLabel} (${formattedModelLabel} · ${source})`
    : `${formattedModelLabel} (${source})`;
  return { label, modelSource: { name: sourceDisplayName(source), model } };
}

function sourceDisplayName(source: string): string {
  switch (source.toLowerCase()) {
    case "api.deepseek.com":
      return translate("agentHost.agentGui.modelSourceDeepSeek");
    case "ollama.com":
      return translate("agentHost.agentGui.modelSourceOllamaCloud");
    default:
      return source;
  }
}

function isModelSourceQualifier(value: string): boolean {
  const source = value.trim();
  if (!source) {
    return false;
  }
  return /^(?:localhost|\[[0-9a-f:]+\]|(?:\d{1,3}\.){3}\d{1,3}|(?:[a-z0-9-]+\.)+[a-z0-9-]+)(?::\d+)?$/iu.test(
    source
  );
}

export function defaultModelDisplayLabel(
  defaultLabel: string,
  resolvedOption: AgentGUIComposerSettingOption | null,
  options: readonly AgentGUIComposerSettingOption[]
): ModelDisplayLabel {
  const display = resolvedOption
    ? modelOptionDisplayLabel(resolvedOption, defaultLabel)
    : { label: defaultLabel };
  if (display.modelSource) {
    return display;
  }
  // Unresolved SDK defaults share a source only in single-endpoint catalogs.
  // Never infer a provider from the model family or the current selection.
  let endpoint = "";
  for (const option of options) {
    if (option.value === "default") continue;
    const host = option.label.match(trailingSourcePattern)?.[2]?.trim() ?? "";
    if (
      option.value.includes("::") ||
      !isModelSourceQualifier(host) ||
      (endpoint && endpoint !== host)
    ) {
      return display;
    }
    endpoint = host;
  }
  return endpoint
    ? {
        ...display,
        modelSource: { name: sourceDisplayName(endpoint), model: display.label }
      }
    : display;
}
