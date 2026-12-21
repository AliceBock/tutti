import { useCallback, useRef, useState, type ComponentProps } from "react";
import { Ellipsis, Network } from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@tutti-os/ui-system";
import { translate } from "../../../i18n";
import {
  resolveAgentTargetPresentation,
  useAgentTargetPresentations
} from "../../../shared/AgentTargetPresentationContext";
import { useAgentConversationMinuteNowUnixMs } from "../../../shared/agentConversation/components/AgentConversationClock";
import { formatConversationRelativeTime } from "../agentGuiNodeViewConversation";
import { resolveAgentGUIConversationSortTimeUnixMs } from "../model/agentGuiConversationModel";
import { handoffSessionTitleSuffix } from "../model/agentHandoffSessionTitle";
import styles from "../AgentGUINode.styles";
import { conversationPlainTitle } from "./agentGUIViewUtils";
import {
  AgentGUIConversationRailItem,
  conversationActivityStatus,
  conversationProviderIcon
} from "./AgentGUIConversationRailItem";
import { AgentHandoffCreateMenu } from "./AgentHandoffCreateMenu";
import { useHandoffSessionNames } from "./useHandoffSessionNames";

type Row = ComponentProps<typeof AgentGUIConversationRailItem>;
type CardProps = Omit<
  Row,
  | "item"
  | "active"
  | "isPendingDeleteConversation"
  | "latestInHandoffGroup"
  | "handoffShortName"
  | "presentation"
> & {
  groupId: string;
  items: readonly Row["item"][];
  activeId?: string;
  pendingDeleteConversationId: string | null;
};
const shortcutLimit = 4;

function GroupTime({ time, labels }: { time: number; labels: Row["labels"] }) {
  const now = useAgentConversationMinuteNowUnixMs();
  return (
    <span className={styles.conversationTime}>
      {formatConversationRelativeTime(time, now, labels)}
    </span>
  );
}

// Register the card for scroll reveal. The transient popover rows are outside the rail.
function ignorePopupRow() {}

export function AgentHandoffGroupCard({
  groupId,
  items,
  activeId,
  pendingDeleteConversationId,
  registerItemElement,
  onSelectConversation,
  ...row
}: CardProps) {
  const { labels, uiLanguage, workspaceId, isRailInteractionLocked } = row;
  const { names } = useHandoffSessionNames(workspaceId);
  const targets = useAgentTargetPresentations();
  const [open, setOpen] = useState(false);
  const active = items.find((item) => item.id === activeId);
  const currentId = active?.id;
  const unsavedVisit = useRef<string | null>(null);
  const memoryKey =
    "tutti:handoff-last:" + JSON.stringify([workspaceId, groupId]);
  const register = useCallback(
    (element: HTMLDivElement | null) => {
      if (!currentId) return;
      registerItemElement(currentId, element);
      if (element) {
        try {
          window.sessionStorage.setItem(memoryKey, currentId);
          unsavedVisit.current = null;
        } catch {
          unsavedVisit.current = currentId;
        }
      }
    },
    [currentId, memoryKey, registerItemElement]
  );
  const first = items[0];
  if (!first) return null;
  let latest: Row["item"] | undefined;
  let latestTime = 0;
  for (const item of items) {
    const time = item.latestHandoffMessageAtUnixMs ?? 0;
    if (
      time > latestTime ||
      (time === latestTime && latest && item.id < latest.id)
    ) {
      latest = item;
      latestTime = time;
    }
  }
  const source = active ?? latest ?? first;
  const title =
    conversationPlainTitle(first, labels, uiLanguage) ||
    labels.untitledConversationTitle;
  const shortcuts = items.slice(0, shortcutLimit);
  if (active && !shortcuts.includes(active))
    shortcuts[shortcutLimit - 1] = active;
  const overflow = items.filter((item) => !shortcuts.includes(item));
  const hiddenStates = overflow.map((item) =>
    conversationActivityStatus(item, labels)
  );
  const alert = ["waiting", "failed", "unread", "working"]
    .map((kind) => hiddenStates.find((status) => status?.kind === kind))
    .find(Boolean);
  const moreLabel = [
    labels.sectionConversations,
    overflow.length ? "+" + overflow.length : null,
    alert?.label
  ]
    .filter(Boolean)
    .join(" · ");
  function select(id: string) {
    if (isRailInteractionLocked()) return;
    setOpen(false);
    onSelectConversation(id);
  }
  function resume() {
    let remembered: string | null;
    try {
      remembered =
        unsavedVisit.current ?? window.sessionStorage.getItem(memoryKey);
    } catch {
      return select(source.id);
    }
    select(items.find((item) => item.id === remembered)?.id ?? source.id);
  }

  return (
    <div
      ref={register}
      className={styles.conversationHandoffGroup}
      data-handoff-group-id={groupId}
      data-active={!!active}
    >
      <button
        type="button"
        className={`ah-group-title ${styles.conversationTitleRow}`}
        title={title}
        onClick={resume}
        onDoubleClick={() => {
          if (!isRailInteractionLocked())
            row.onRequestRenameConversation(source);
        }}
      >
        <Network
          aria-hidden="true"
          className={styles.conversationProviderIcon}
        />
        <span className={styles.conversationTitle}>{title}</span>
      </button>
      <AgentHandoffCreateMenu
        source={source}
        isLocked={isRailInteractionLocked}
      />
      <div className="ah-group-members">
        {shortcuts.map((item) => {
          const target = resolveAgentTargetPresentation({
            agentTargetId: item.agentTargetId ?? "",
            agentTargets: targets,
            workspaceId
          });
          const agent = target?.name || item.provider;
          const status = conversationActivityStatus(item, labels);
          const prefs = names.get(item.id);
          const name =
            prefs?.shortName ||
            (conversationPlainTitle(item, labels, uiLanguage) || title) +
              handoffSessionTitleSuffix(item.handoffOrdinal);
          const stateLabel =
            status?.label ??
            (item.status === "completed"
              ? translate("agentHost.workspaceAgentStatusCompleted")
              : item.status === "canceled"
                ? translate("agentHost.workspaceAgentStatusCanceled")
                : translate("agentHost.workspaceAgentStatusReady"));
          const hint = [agent, name, prefs?.task, stateLabel]
            .filter(Boolean)
            .join(" · ");
          return (
            <button
              type="button"
              key={item.id}
              title={hint}
              aria-label={hint}
              aria-current={active === item ? "page" : undefined}
              data-status={status?.kind}
              onClick={() => select(item.id)}
            >
              {conversationProviderIcon(item, target) ??
                agent.slice(0, 1).toUpperCase()}
              {item === latest && (
                <span
                  role="img"
                  className={styles.conversationHandoffLatestDot}
                  aria-label={translate(
                    "agentHost.agentGui.latestHandoffConversation"
                  )}
                />
              )}
            </button>
          );
        })}
        <Popover
          open={open}
          onOpenChange={(next) => {
            if (!next || !isRailInteractionLocked()) setOpen(next);
          }}
        >
          <PopoverTrigger asChild>
            <button
              className="nodrag"
              type="button"
              aria-label={moreLabel}
              title={moreLabel}
              data-status={alert?.kind}
            >
              {overflow.length ? "+" + overflow.length : <Ellipsis size={15} />}
            </button>
          </PopoverTrigger>
          <PopoverContent
            className="nodrag w-72 max-h-[min(360px,var(--radix-popover-content-available-height))] overflow-y-auto p-1"
            aria-label={title}
            side="right"
            align="start"
            collisionPadding={8}
          >
            {open &&
              [...overflow, ...shortcuts].map((item) => (
                <AgentGUIConversationRailItem
                  {...row}
                  key={item.id}
                  item={item}
                  handoffShortName={names.get(item.id)?.shortName}
                  active={item === active}
                  latestInHandoffGroup={item === latest}
                  isPendingDeleteConversation={
                    item.id === pendingDeleteConversationId
                  }
                  onSelectConversation={select}
                  registerItemElement={ignorePopupRow}
                />
              ))}
          </PopoverContent>
        </Popover>
        <GroupTime
          time={latestTime || resolveAgentGUIConversationSortTimeUnixMs(first)}
          labels={labels}
        />
      </div>
    </div>
  );
}
