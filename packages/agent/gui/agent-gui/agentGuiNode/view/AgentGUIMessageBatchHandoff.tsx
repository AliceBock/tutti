import { useMemo, useState, type ReactNode } from "react";
import {
  Button,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger
} from "@tutti-os/ui-system";
import { CheckSquare, ListChecks, Square } from "lucide-react";
import { translate } from "../../../i18n";
import { AgentMessageBatchActionContext } from "../../../shared/agentConversation/components/agentMessageBatchActionContext";
import type {
  AgentMessageContentVM,
  AgentMessageRowVM
} from "../../../shared/agentConversation/contracts/agentMessageRowVM";
import type { AgentConversationVM } from "../../../shared/agentConversation/contracts/agentConversationVM";
import type { AgentGUIAgentTarget } from "../../../types";
import { useAgentHandoffDestinations } from "../composer/agentHandoffDestinations";
import type { AgentHandoffMenuLabels } from "../composer/AgentHandoffMenu";
import type {
  AgentComposerQuoteBlock,
  AgentComposerQuoteSource
} from "../model/agentGuiNodeTypes";
import {
  isAgentComposerReplyReferenceValid,
  isSafeHandoffReferenceId
} from "../model/agentComposerQuoteReference";
import {
  AgentGUIBatchHandoffMenu,
  type AgentGUIBatchHandoff
} from "./AgentGUIBatchHandoffMenu";

function selectableMessage(
  row: AgentMessageRowVM,
  part: AgentMessageContentVM,
  source: AgentComposerQuoteSource
): AgentComposerQuoteBlock | null {
  if (
    part.visibleError ||
    part.systemNotice ||
    part.contentKind === "tutti-checkpoint-wake" ||
    (row.speaker === "user" ? part !== row.messages[0] : !part.isTurnFinalText)
  )
    return null;
  const item = part.sourceTimelineItems?.find(
    (candidate) =>
      candidate.agentSessionId === source.agentSessionId &&
      candidate.turnId === part.turnId &&
      candidate.itemType === "message." + row.speaker &&
      candidate.persistedMessageId &&
      (row.speaker === "user" || candidate.status === "completed")
  );
  const messageId = item?.persistedMessageId;
  if (!messageId) return null;
  const replyReference = {
    turnId: part.turnId,
    messageId,
    author: row.speaker
  };
  if (!isAgentComposerReplyReferenceValid({ source, replyReference }))
    return null;
  return {
    type: "quote",
    id: JSON.stringify([
      source.workspaceId,
      source.agentSessionId,
      part.turnId,
      messageId
    ]),
    source,
    text:
      row.speaker === "user"
        ? row.messages
            .map((message) => message.body)
            .filter(Boolean)
            .join("\n\n")
        : part.body,
    replyReference
  };
}

export function AgentGUIMessageBatchHandoff({
  children,
  conversation,
  labels,
  onHandoff,
  source,
  targets,
  showOwnershipLabels
}: {
  children: ReactNode;
  conversation: AgentConversationVM | null;
  labels: Pick<
    AgentHandoffMenuLabels,
    "deviceSource" | "menu" | "self" | "shared"
  >;
  onHandoff?: AgentGUIBatchHandoff;
  source: AgentComposerQuoteSource | null;
  targets: readonly AgentGUIAgentTarget[];
  showOwnershipLabels: boolean;
}) {
  const destination = useAgentHandoffDestinations();
  const enabled = Boolean(onHandoff && destination);
  const scope =
    source && JSON.stringify([source.workspaceId, source.agentSessionId]);
  const [state, setState] = useState<{
    scope: typeof scope;
    ids: ReadonlySet<string> | null;
  }>({ scope, ids: null });
  if (state.scope !== scope) setState({ scope, ids: null });
  const selection = state.scope === scope ? state.ids : null;
  const setSelection = (ids: ReadonlySet<string> | null) =>
    setState({ scope, ids });
  const workspaceId = source?.workspaceId ?? "";
  const agentSessionId = source?.agentSessionId ?? "";
  const agentTargetId = source?.agentTargetId;
  const agentLabel = source?.agentLabel ?? "";
  const title = source?.title ?? "";
  const persistedSession = conversation?.sourceDetail.session;
  const sourceMatches =
    isSafeHandoffReferenceId(workspaceId) &&
    persistedSession?.agentSessionId === agentSessionId &&
    persistedSession.workspaceId === workspaceId;
  const activeSource = useMemo(
    () =>
      sourceMatches
        ? { workspaceId, agentSessionId, agentTargetId, agentLabel, title }
        : null,
    [
      workspaceId,
      agentSessionId,
      agentTargetId,
      agentLabel,
      title,
      sourceMatches
    ]
  );
  const quotes = useMemo(() => {
    if (!enabled || !activeSource || !selection?.size || !conversation)
      return [];
    const selected = new Map<string, AgentComposerQuoteBlock>();
    for (const row of conversation.rows) {
      if (row.kind !== "message") continue;
      for (const part of row.messages) {
        const entry = selectableMessage(row, part, activeSource);
        if (entry && selection.has(entry.id) && !selected.has(entry.id))
          selected.set(entry.id, entry);
      }
    }
    return [...selected.values()];
  }, [activeSource, conversation, enabled, selection]);
  const unavailable = selection !== null && quotes.length !== selection.size;
  const cancel = () => setSelection(null);

  // Only the identities still available for editing affect the row actions.
  // Transcript updates can refresh previews without changing this context.
  const visibleIds = unavailable
    ? quotes.map((quote) => quote.id).join("\0")
    : null;
  const messageActions = useMemo(() => {
    if (!enabled || !activeSource) return null;
    const editableSelection =
      visibleIds === null
        ? selection
        : new Set(visibleIds ? visibleIds.split("\0") : []);
    return {
      selecting: selection !== null,
      render(row: AgentMessageRowVM, part: AgentMessageContentVM) {
        const entry = selectableMessage(row, part, activeSource);
        if (!entry) return null;
        if (!selection)
          return (
            <TooltipProvider delayDuration={120} disableHoverableContent>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    className="nodrag size-[22px] min-h-0 p-0"
                    aria-label={translate(
                      "agentHost.agentGui.handoffSelectMessages"
                    )}
                    onClick={() =>
                      setState({ scope, ids: new Set([entry.id]) })
                    }
                  >
                    <ListChecks aria-hidden className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="top">
                  {translate("agentHost.agentGui.handoffBatchTooltip")}
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          );
        const selected = selection.has(entry.id);
        return (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            role="checkbox"
            aria-checked={selected}
            aria-label={translate("agentHost.agentGui.handoffSelectMessage", {
              message: entry.text.slice(0, 80) || activeSource.title
            })}
            onClick={() => {
              const next = new Set(editableSelection);
              if (next.has(entry.id)) next.delete(entry.id);
              else next.add(entry.id);
              setState({ scope, ids: next });
            }}
          >
            {selected ? (
              <CheckSquare aria-hidden size={16} />
            ) : (
              <Square aria-hidden size={16} />
            )}
          </Button>
        );
      }
    };
  }, [activeSource, enabled, scope, selection, visibleIds]);

  return (
    <AgentMessageBatchActionContext.Provider value={messageActions}>
      {enabled && onHandoff && selection ? (
        <div className="flex flex-wrap items-center gap-2 px-3 py-1">
          <span role="status">
            {translate("agentHost.agentGui.handoffMessageSelectionCount", {
              count: selection.size
            })}
          </span>
          <AgentGUIBatchHandoffMenu
            quotes={quotes}
            selectedCount={selection.size}
            labels={labels}
            targets={targets}
            onHandoff={onHandoff}
            onComplete={cancel}
            showOwnershipLabels={showOwnershipLabels}
          />
          <Button type="button" size="sm" variant="ghost" onClick={cancel}>
            {translate("agentHost.agentGui.handoffCancelName")}
          </Button>
          {unavailable ? (
            <span role="alert">
              {translate("agentHost.agentGui.handoffBatchSelectionUnavailable")}
            </span>
          ) : null}
        </div>
      ) : null}
      {children}
    </AgentMessageBatchActionContext.Provider>
  );
}
