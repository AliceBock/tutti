import type { ConversationSection } from "../agentGuiNodeViewConversation";
import {
  groupConversationRailVisibleItems,
  insertConversationRailSectionOverlay
} from "./agentGuiConversationRail";

export function projectConversationRailSectionPage({
  section,
  activeConversation,
  isCollapsed,
  itemLimit
}: {
  section: ConversationSection;
  activeConversation: ConversationSection["items"][number] | null;
  isCollapsed: boolean;
  itemLimit: number;
}) {
  const pageableItems = section.items.filter(
    (item) => item.projectionSource === undefined
  );
  const pageableIds = new Set(pageableItems.map((item) => item.id));
  const orderedItems = [
    ...section.items.filter((item) => item.projectionSource !== undefined),
    ...pageableItems
  ];
  const entries = groupConversationRailVisibleItems(
    activeConversation
      ? insertConversationRailSectionOverlay(
          section.kind,
          orderedItems,
          activeConversation
        )
      : orderedItems
  ).map((entry) => ({
    entry,
    members: entry.kind === "single" ? [entry.item] : entry.items
  }));
  const pageableEntries = entries.filter(({ members }) =>
    members.some((member) => pageableIds.has(member.id))
  );
  const page = new Set(isCollapsed ? [] : pageableEntries.slice(0, itemLimit));
  // Keep the entire card if a member is shown as a live or selected overlay.
  const visible = isCollapsed
    ? []
    : entries.filter(
        (candidate) =>
          page.has(candidate) ||
          candidate.members.some(
            (member) =>
              member.projectionSource !== undefined ||
              member.id === activeConversation?.id ||
              member.status === "working" ||
              member.status === "waiting"
          )
      );
  return {
    visibleEntries: visible.map(({ entry }) => entry),
    visibleItems: visible.flatMap(({ members }) => members),
    visibleEntryCount: page.size,
    pageableEntryCount: pageableEntries.length
  };
}
