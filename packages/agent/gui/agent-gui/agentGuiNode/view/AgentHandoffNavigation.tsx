import {
  useContext,
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode
} from "react";
import {
  ChevronLeft,
  ChevronRight,
  Network,
  ArrowRight,
  CheckSquare,
  Square,
  Trash2
} from "lucide-react";
import { HandoffDeleteDialog } from "./HandoffDeleteDialog";
import { useHandoffSessionNames } from "./useHandoffSessionNames";
import {
  AgentGUIBatchHandoffMenu,
  type AgentGUIBatchHandoff
} from "./AgentGUIBatchHandoffMenu";
import type { AgentHandoffMenuLabels } from "../composer/AgentHandoffMenu";
import type { AgentComposerQuoteBlock } from "../model/agentGuiNodeTypes";
import { HandoffMapControls, type MapControls } from "./HandoffMapControls";
import { AgentHandoffCreateMenu } from "./AgentHandoffCreateMenu";
import { translate } from "../../../i18n";
import type { AgentGUIAgentTarget } from "../../../types";
import type { WorkspaceLinkAction } from "../../../actions/workspaceLinkActions";
import type { AgentGUIConversationSummary } from "../model/agentGuiConversationTypes";
import {
  AgentHandoffDestinationLoader,
  type AgentHandoffDestination
} from "../composer/agentHandoffDestinations";
import { resolveComposerProviderTargetIconUrl } from "../composer/AgentComposerChrome";
import { resolveAgentGUIConversationDisplayTitle } from "../../../shared/agentConversationTitleProjection";
import { handoffSessionTitleSuffix } from "../model/agentHandoffSessionTitle";
import { resolveAgentSessionMentionLinkAction } from "../../../actions/portableWorkspaceNavigationActions";
import type { AgentConversationVM } from "../../../shared/agentConversation/contracts/agentConversationVM";

import type { HandoffJump as Jump } from "./useHandoffReplyJump";
type Visit = { id: string; jump?: Jump };
type History = {
  scope: string;
  recent: Transfer[];
  back: Visit[];
  next: Visit[];
  current: Visit;
};
type Member = AgentHandoffDestination & {
  label: string;
  tabSuffix: string;
  shortName?: string;
  task?: string;
  target?: AgentGUIAgentTarget;
  status?: string;
};
type Transfer = {
  id: string;
  snippet: string;
  from: string;
  to: string;
  at: number;
  jump?: Jump;
};
interface Input {
  workspaceId: string;
  active: string | null;
  batchHandoff?: AgentGUIBatchHandoff;
  batchMenuLabels?: Pick<
    AgentHandoffMenuLabels,
    "deviceSource" | "menu" | "self" | "shared"
  >;
  showHandoffTargetOwnershipLabels?: boolean;
  groupId?: string | null;
  targets: readonly AgentGUIAgentTarget[];
  conversations: readonly AgentGUIConversationSummary[];
  select: (id: string) => void;
  deletedSessionIds?: Readonly<Record<string, true>>;
  onConfirmDeleteConversation?: (id: string) => void;
  deleting?: boolean;
  source?: AgentGUIConversationSummary | null;
  fallback?: (action: WorkspaceLinkAction) => void;
  conversation?: AgentConversationVM | null;
}

function sessionTree(members: Member[]) {
  const byId = new Map(members.map((m) => [m.agentSessionId, m]));
  const seen = new Set<string>();
  const ordered: { member: Member; depth: number }[] = [];
  function add(member: Member, depth: number) {
    if (seen.has(member.agentSessionId)) return;
    seen.add(member.agentSessionId);
    ordered.push({ member, depth });
    for (const child of members)
      if (child.sourceSessionId === member.agentSessionId)
        add(child, depth + 1);
  }
  for (const m of members)
    if (!m.sourceSessionId || !byId.has(m.sourceSessionId)) add(m, 0);
  // Legacy links may have no root. Show each real session at most once.
  for (const m of members) add(m, 0);
  return ordered;
}

function displayName(m: Member) {
  return [m.label, m.shortName, m.task].filter(Boolean).join(" · ");
}

function badge(m: Member) {
  return m.target ? (
    <img
      width={18}
      height={18}
      draggable={false}
      src={resolveComposerProviderTargetIconUrl(m.target)}
      alt=""
    />
  ) : (
    <span aria-hidden="true" className="ah-initial">
      {m.label.slice(0, 1)}
    </span>
  );
}

// The map shows creation links. Recent references come only from visible user messages.
function recentReferences(
  conversation: AgentConversationVM | null | undefined,
  workspaceId: string
) {
  const items: Transfer[] = [];
  if (!conversation) return items;
  const to = conversation.sourceDetail.session.agentSessionId;
  for (
    let i = conversation.rows.length - 1;
    i >= Math.max(0, conversation.rows.length - 64) && items.length < 6;
    i--
  ) {
    const row = conversation.rows[i];
    if (row?.kind !== "message" || row.speaker !== "user") continue;
    for (const message of row.messages) {
      for (const link of message.body.matchAll(
        /\]\((mention:\/\/agent-session\/[^)\s]+)\)/gu
      )) {
        const action = resolveAgentSessionMentionLinkAction({
          href: link[1]!,
          source: "agent-markdown"
        });
        if (!action?.replyReference || action.workspaceId !== workspaceId)
          continue;
        items.push({
          id: JSON.stringify([to, message.id, link.index]),
          snippet: message.body
            .slice(0, 100)
            .split("\n", 1)[0]!
            .split("[", 1)[0]!
            .trim(),
          to,
          from: action.agentSessionId,
          at: message.occurredAtUnixMs ?? 0,
          jump: { sessionId: action.agentSessionId, ...action.replyReference }
        });
      }
    }
  }
  return items;
}

// A leaf occupies one column even when sibling branches end at different depths.
function mapLayout(ordered: ReturnType<typeof sessionTree>) {
  let leaves = 0;
  let depth = 0;
  for (const [index, node] of ordered.entries()) {
    depth = Math.max(depth, node.depth);
    if ((ordered[index + 1]?.depth ?? 0) <= node.depth) leaves++;
  }
  return {
    columns: leaves,
    // Share a fixed indentation budget across all generations in the outline.
    style: {
      "--ah-step": `min(14px, ${14 / Math.max(1, depth)}cqi)`
    } as CSSProperties
  };
}

function revealCurrentSession(node: HTMLElement | null) {
  node?.scrollIntoView?.({ block: "nearest", inline: "nearest" });
}

export function useHandoffNavigation({
  workspaceId,
  active,
  batchHandoff,
  batchMenuLabels,
  showHandoffTargetOwnershipLabels,
  groupId,
  targets,
  conversations,
  select,
  deletedSessionIds,
  onConfirmDeleteConversation,
  deleting,
  source,
  fallback,
  conversation
}: Input) {
  const load = useContext(AgentHandoffDestinationLoader);
  const { names, save } = useHandoffSessionNames(workspaceId);
  const scope = JSON.stringify([workspaceId, groupId]);
  const [result, setResult] = useState<{
    scope: string;
    items: readonly AgentHandoffDestination[];
  }>();
  const [opened, setOpened] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<{
    scope: string;
    id: string;
  } | null>(null);
  const [history, setHistory] = useState<History>();
  const [error, setError] = useState<string | null>(null);
  const panelRef = useRef<HTMLElement>(null);
  const signature = groupId
    ? conversations
        .filter((s) => s.handoffGroupId === groupId)
        .map((s) => s.id)
        .sort()
        .join("\n")
    : "";
  useEffect(() => {
    if (!load || !groupId || !active) return;
    let live = true;
    void load(active, true).then(
      (items) => {
        if (live) setResult({ scope, items });
      },
      () => {
        if (live) setResult(undefined);
      }
    );
    return () => {
      live = false;
    };
  }, [load, active, groupId, scope, signature]);

  const members: Member[] = [];
  if (load && active && groupId && result?.scope === scope) {
    for (const item of result.items) {
      if (deletedSessionIds?.[item.agentSessionId]) continue;
      const summary =
        conversations.find((s) => s.id === item.agentSessionId) ??
        (source?.id === item.agentSessionId ? source : undefined);
      if (summary?.hiddenFromRail) continue;
      const target = targets.find(
        (t) => (t.agentTargetId ?? t.targetId) === item.agentTargetId
      );
      const preferences = names.get(item.agentSessionId);
      const unnamed = translate("agentHost.agentGui.handoffUnnamedSession");
      const title =
        resolveAgentGUIConversationDisplayTitle(summary ?? item, unnamed) ||
        item.title ||
        unnamed;
      const suffix = handoffSessionTitleSuffix(
        summary?.handoffOrdinal ?? item.ordinal
      );
      members.push({
        ...item,
        ...preferences,
        target,
        title,
        label: (target?.label || item.title || unnamed) + suffix,
        tabSuffix: preferences?.shortName ? "" : suffix,
        status: summary?.needsUserAction
          ? "waiting"
          : summary?.hasUnreadCompletion
            ? "unread"
            : summary?.status
      });
    }
  }
  const find = (id: string) => members.find((m) => m.agentSessionId === id);
  const enabled = !!active && members.length > 1 && !!find(active);
  const current =
    history?.scope === scope && history.current.id === active
      ? history
      : undefined;
  const isOpen = enabled && scope === opened;
  const back = current?.back.filter((v) => find(v.id)) ?? [];
  const next = current?.next.filter((v) => find(v.id)) ?? [];
  const here = current?.current ?? { id: active ?? "" };
  function recentItems() {
    const previous = current?.recent ?? [];
    if (
      !conversation ||
      conversation.sourceDetail.session.agentSessionId !== active
    )
      return previous;
    return [
      ...recentReferences(conversation, workspaceId),
      ...previous.filter((it) => it.to !== active)
    ]
      .filter((it) => find(it.from) && find(it.to))
      .sort((a, b) => b.at - a.at)
      .slice(0, 6);
  }
  function visit(v: Visit, direction?: "back" | "next") {
    if (!find(v.id)) {
      setError(scope);
      return;
    }
    if (
      panelRef.current &&
      getComputedStyle(panelRef.current).position === "absolute"
    )
      setOpened(null);
    if (v.id === active && !v.jump) return;
    setError(null);
    setHistory({
      scope,
      recent: recentItems(),
      current: v,
      back:
        direction === "back" ? back.slice(0, -1) : [...back, here].slice(-32),
      next:
        direction === "back"
          ? [...next, here]
          : direction === "next"
            ? next.slice(0, -1)
            : []
    });
    if (active !== v.id) select(v.id);
  }
  function onLinkAction(action: WorkspaceLinkAction) {
    if (action.type === "open-agent-session" && action.replyReference && load) {
      if (action.workspaceId !== workspaceId || !enabled) {
        setError(scope);
        return;
      }
      visit({
        id: action.agentSessionId,
        jump: { sessionId: action.agentSessionId, ...action.replyReference }
      });
      return;
    }
    fallback?.(action);
  }
  const ordered = sessionTree(members);
  const deleteTarget =
    pendingDelete?.scope === scope ? find(pendingDelete.id) : undefined;
  const deleteLabel = translate("agentHost.agentGui.deleteSession");
  function deleteButton(m: Member, name: string) {
    if (!onConfirmDeleteConversation) return null;
    return (
      <button
        type="button"
        className="ah-delete"
        title={deleteLabel}
        aria-label={deleteLabel + " " + name}
        disabled={deleting}
        onClick={() => setPendingDelete({ scope, id: m.agentSessionId })}
      >
        <Trash2 />
      </button>
    );
  }
  function branch(index: number, controls: MapControls): ReactNode {
    const { member: m, depth } = ordered[index]!;
    const children: ReactNode[] = [];
    for (
      let n = index + 1;
      n < ordered.length && ordered[n]!.depth > depth;
      n++
    ) {
      if (ordered[n]!.depth === depth + 1) children.push(branch(n, controls));
    }
    return (
      <li key={m.agentSessionId}>
        <div className="ah-node">
          <button
            type="button"
            ref={m.agentSessionId === active ? revealCurrentSession : null}
            data-map-member={m.agentSessionId}
            aria-pressed={controls.selected?.has(m.agentSessionId)}
            title={m.title}
            aria-label={displayName(m)}
            aria-current={m.agentSessionId === active ? "page" : undefined}
            onClick={(event) => {
              if (!controls.pick(m.agentSessionId, event))
                visit({ id: m.agentSessionId });
            }}
          >
            {controls.selected ? (
              controls.selected.has(m.agentSessionId) ? (
                <CheckSquare aria-hidden size={16} />
              ) : (
                <Square aria-hidden size={16} />
              )
            ) : (
              badge(m)
            )}
            <span>
              <b>{m.label}</b>
              {m.shortName || (m.title && m.title !== m.label) ? (
                <small>{m.shortName || m.title}</small>
              ) : null}
              {m.task && <small className="ah-task">{m.task}</small>}
            </span>
            <i data-status={m.status} />
          </button>
          {controls.actions(
            m.agentSessionId,
            displayName(m),
            deleteButton(m, displayName(m))
          )}
        </div>
        {children.length ? <ul>{children}</ul> : null}
      </li>
    );
  }
  const title = translate("agentHost.agentGui.handoffMap");
  const recent = isOpen ? recentItems() : [];
  const tabs = enabled ? (
    <nav className="ah-tabs nodrag" aria-label={title}>
      <button
        type="button"
        disabled={!back.length}
        title={back.length ? find(back.at(-1)!.id)?.label : undefined}
        aria-label={translate("agentHost.agentGui.handoffBack")}
        onClick={() => visit(back.at(-1)!, "back")}
      >
        <ChevronLeft />
      </button>
      <button
        type="button"
        disabled={!next.length}
        title={next.length ? find(next.at(-1)!.id)?.label : undefined}
        aria-label={translate("agentHost.agentGui.handoffForward")}
        onClick={() => visit(next.at(-1)!, "next")}
      >
        <ChevronRight />
      </button>
      <div className="ah-tablist">
        {ordered.map(({ member: m }) => {
          const name = m.shortName || m.title;
          const tabLabel = [name + m.tabSuffix, m.task]
            .filter(Boolean)
            .join(" · ");
          return (
            <div
              className="ah-tab"
              key={m.agentSessionId}
              ref={active === m.agentSessionId ? revealCurrentSession : null}
              data-current={m.agentSessionId === active}
            >
              <button
                type="button"
                className="ah-tab-select"
                aria-label={tabLabel}
                title={m.target ? m.target.label + " · " + tabLabel : tabLabel}
                aria-current={m.agentSessionId === active ? "page" : undefined}
                onClick={() => visit({ id: m.agentSessionId })}
              >
                {badge(m)}
                <span>
                  <span className="flex">
                    <span className="truncate">{name}</span>
                    {m.tabSuffix && (
                      <span className="ah-tab-suffix">{m.tabSuffix}</span>
                    )}
                  </span>
                  {m.task && <small className="ah-task">{m.task}</small>}
                </span>
                <i data-status={m.status} />
              </button>
              {deleteButton(m, tabLabel)}
            </div>
          );
        })}
      </div>
      <AgentHandoffCreateMenu source={source?.id === active ? source : null} />
      <button
        className="ah-toggle"
        type="button"
        aria-label={title}
        title={title}
        aria-expanded={isOpen}
        onClick={() => setOpened(isOpen ? null : scope)}
      >
        <Network />
        <span>{title}</span>
      </button>
      {deleteTarget && onConfirmDeleteConversation && (
        <HandoffDeleteDialog
          id={deleteTarget.agentSessionId}
          name={[
            deleteTarget.label,
            deleteTarget.shortName ||
              (deleteTarget.title !== deleteTarget.label && deleteTarget.title),
            deleteTarget.task
          ]
            .filter(Boolean)
            .join(" · ")}
          disabled={deleting}
          close={() => setPendingDelete(null)}
          confirm={onConfirmDeleteConversation}
        />
      )}
    </nav>
  ) : null;
  const panel = isOpen ? (
    <aside
      ref={panelRef}
      className="ah-panel nodrag"
      aria-label={title}
      onKeyDown={(e) => {
        if (e.key === "Escape") setOpened(null);
      }}
    >
      <HandoffMapControls
        key={scope}
        members={ordered.map(({ member }) => member)}
        save={save}
        close={() => setOpened(null)}
        layout={mapLayout(ordered)}
        renderTransfer={
          batchHandoff && batchMenuLabels
            ? (ids, count, reset) => {
                const quotes: AgentComposerQuoteBlock[] = ids.flatMap((id) => {
                  const member = find(id);
                  if (!member) return [];
                  return [
                    {
                      id: JSON.stringify([workspaceId, id]),
                      type: "quote" as const,
                      text: displayName(member),
                      source: {
                        workspaceId,
                        agentSessionId: id,
                        agentTargetId: member.agentTargetId,
                        agentLabel:
                          member.target?.label ??
                          translate(
                            "agentHost.agentGui.handoffBatchUnknownAgent"
                          ),
                        title:
                          (member.shortName || member.title) +
                          handoffSessionTitleSuffix(member.ordinal)
                      },
                      sessionReference: true as const
                    }
                  ];
                });
                return (
                  <AgentGUIBatchHandoffMenu
                    labels={batchMenuLabels}
                    onComplete={reset}
                    onHandoff={batchHandoff}
                    quotes={quotes}
                    selectedCount={count}
                    showOwnershipLabels={showHandoffTargetOwnershipLabels}
                    targets={targets}
                  />
                );
              }
            : undefined
        }
      >
        {(controls) =>
          ordered.map(({ depth }, i) =>
            depth === 0 ? branch(i, controls) : null
          )
        }
      </HandoffMapControls>
      {recent.length > 0 ? (
        <div className="ah-recent">
          <b>{translate("agentHost.agentGui.handoffRecentReferences")}</b>
          {recent.map((it) => {
            const source = find(it.from),
              dest = find(it.to);
            return source && dest ? (
              <button
                type="button"
                key={it.id}
                onClick={() => visit({ id: it.from, jump: it.jump })}
              >
                <span className="ah-route">
                  {badge(source)}
                  <span>{source.label}</span>
                  <ArrowRight />
                  {badge(dest)}
                  <span>{dest.label}</span>
                  {it.at ? (
                    <time>
                      {new Date(it.at).toLocaleTimeString(undefined, {
                        hour: "2-digit",
                        minute: "2-digit"
                      })}
                    </time>
                  ) : null}
                </span>
                {it.snippet ? (
                  <span className="ah-snippet">{it.snippet}</span>
                ) : null}
              </button>
            ) : null;
          })}
        </div>
      ) : null}
    </aside>
  ) : null;
  const alert =
    error === scope ? (
      <div role="alert" className="ah-alert">
        {translate("agentHost.agentGui.handoffJumpUnavailable")}
        <button type="button" onClick={() => setError(null)}>
          {translate("agentHost.agentGui.handoffDismiss")}
        </button>
      </div>
    ) : null;
  return {
    tabs,
    panel,
    alert,
    onLinkAction: load ? onLinkAction : fallback,
    jump: current?.current.jump,
    unavailable: () => setError(scope)
  };
}
