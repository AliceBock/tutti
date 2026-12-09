import type { AgentSlashPaletteEntry } from "../AgentSlashCommandPalette";
import type { AgentGUIProviderSkillOption } from "./agentGuiNodeTypes";
import { skillTriggerForPrefix } from "./agentSkillOptions";
import type { AgentSlashCommandPolicy } from "./agentSlashCommandProviderPolicy";

const firstCommandNames = [
  "compact",
  "status",
  "context",
  "model",
  "permission"
];

export function nativeSlashCommandNames(
  policy?: AgentSlashCommandPolicy | null
) {
  return new Set(
    [
      ...firstCommandNames,
      ...(policy?.commandEffects ?? []).map((entry) => entry.command)
    ].map(normalizedTrigger)
  );
}

export function normalizedTrigger(value: string): string {
  return value
    .trim()
    .replace(/^[/$]/, "")
    .toLowerCase();
}

export function dedupePaletteSkills(
  skills: readonly AgentGUIProviderSkillOption[],
  prefix: "$" | "/" | undefined,
  excludedTriggers: ReadonlySet<string>
): AgentGUIProviderSkillOption[] {
  const seen = new Set(excludedTriggers);
  return skills.filter((skill) => {
    const trigger = normalizedTrigger(skillTriggerForPrefix(skill, prefix));
    if (!trigger || seen.has(trigger)) return false;
    seen.add(trigger);
    return true;
  });
}

export function slashPaletteEntryGroup(entry: AgentSlashPaletteEntry) {
  if (entry.type !== "skill") return entry.type;
  if (
    entry.skill.sourceKind === "connector" ||
    entry.skill.kind === "connector"
  ) {
    return "connector";
  }
  if (entry.skill.kind !== "skill" && entry.skill.sourceKind === "plugin") {
    return "plugin";
  }
  return "skill";
}

const groupOrder = {
  capability: 0,
  command: 1,
  skill: 2,
  plugin: 3,
  connector: 4
};

export function orderSlashPaletteEntries(
  entries: AgentSlashPaletteEntry[],
  query: string
): AgentSlashPaletteEntry[] {
  const keyword = normalizedTrigger(query);
  function rank(entry: AgentSlashPaletteEntry): number {
    const label = normalizedTrigger(entry.label);
    if (keyword)
      return label === keyword ? 0 : label.startsWith(keyword) ? 1 : 2;
    if (entry.type !== "command") return 0;
    const position = firstCommandNames.indexOf(
      normalizedTrigger(entry.command.name)
    );
    return position < 0 ? firstCommandNames.length : position;
  }
  return entries.sort(
    (a, b) =>
      groupOrder[slashPaletteEntryGroup(a)] -
        groupOrder[slashPaletteEntryGroup(b)] ||
      rank(a) - rank(b) ||
      a.label.localeCompare(b.label, "en", { sensitivity: "base" })
  );
}
