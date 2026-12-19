import type { AgentGUIComposerSettingOption } from "./agentGuiNodeTypes";

export interface ModelDisplayLabel {
  label: string;
  /** Keep this part of the full label visible when the model name overflows. */
  modelSourceSuffix?: string;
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

// Model catalogs can qualify option values as `provider::model` or append an
// endpoint host such as `(api.deepseek.com)` to the label. Keep that source
// suffix in the rendered label so identically named models from different
// providers remain distinguishable in the picker, trigger, and search results.
export function modelOptionDisplayLabel(
  option: Pick<AgentGUIComposerSettingOption, "label" | "value" | "sourceName">,
  defaultLabel?: string
): ModelDisplayLabel {
  const providerSeparator = option.value.indexOf("::");
  const providerFallback =
    providerSeparator > 0
      ? option.value.slice(0, providerSeparator).trim()
      : "";
  const trailingSource = option.label.match(/^(.*?)\s*\(([^()]*)\)\s*$/u);
  const trailingSourceText = trailingSource?.[2]?.trim() ?? "";
  const keepTrailingSource =
    providerSeparator > 0 ||
    (Boolean(trailingSourceText) && trailingSourceText === option.sourceName) ||
    isModelSourceQualifier(trailingSourceText);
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
  if (defaultLabel) {
    const modelSourceSuffix = ` · ${source})`;
    const label = `${defaultLabel} (${formattedModelLabel}${modelSourceSuffix}`;
    return { label, modelSourceSuffix };
  }
  const modelSourceSuffix = ` (${source})`;
  return { label: formattedModelLabel + modelSourceSuffix, modelSourceSuffix };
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
  resolvedOption: AgentGUIComposerSettingOption | null
): ModelDisplayLabel {
  return resolvedOption
    ? modelOptionDisplayLabel(resolvedOption, defaultLabel)
    : { label: defaultLabel };
}
