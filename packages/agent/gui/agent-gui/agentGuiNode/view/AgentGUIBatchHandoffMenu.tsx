import { useRef, useState } from "react";
import { translate } from "../../../i18n";
import type { AgentGUIAgentTarget } from "../../../types";
import {
  AgentHandoffMenu,
  type AgentHandoffMenuLabels
} from "../composer/AgentHandoffMenu";
import {
  useAgentHandoffDestinations,
  type AgentHandoffTarget
} from "../composer/agentHandoffDestinations";
import type { AgentComposerQuoteBlock } from "../model/agentGuiNodeTypes";

export type AgentGUIBatchHandoff = (
  target: AgentHandoffTarget,
  sourceAgentSessionId: string,
  quotes: readonly AgentComposerQuoteBlock[],
  requestId: string,
  isCurrent: () => boolean
) => void | boolean | Promise<void | boolean>;

type Props = {
  quotes: readonly AgentComposerQuoteBlock[];
  selectedCount: number;
  labels: Pick<
    AgentHandoffMenuLabels,
    "deviceSource" | "menu" | "self" | "shared"
  >;
  targets: readonly AgentGUIAgentTarget[];
  onHandoff: AgentGUIBatchHandoff;
  onComplete: () => void;
  showOwnershipLabels?: boolean;
};

/** One destination choice for a frozen ordered selection. */
export function AgentGUIBatchHandoffMenu({
  quotes,
  selectedCount,
  labels,
  targets,
  onHandoff,
  onComplete,
  showOwnershipLabels
}: Props) {
  const destination = useAgentHandoffDestinations();
  const [busy, setBusy] = useState(false);
  const activeOperation = useRef<string | null>(null);
  const choices = useRef(new Map<string, string>());
  const identity = JSON.stringify(quotes.map((quote) => quote.id));
  const marker = useRef<HTMLSpanElement | null>(null);
  if (!destination) return null;
  const source = destination.source;
  const label = translate("agentHost.agentGui.handoffSelected");
  const markerKey = JSON.stringify([source, identity, selectedCount]);
  const excludedSessionIds = new Set(
    quotes.flatMap((quote) =>
      quote.source ? [quote.source.agentSessionId] : []
    )
  );

  async function transfer(target: AgentHandoffTarget) {
    const mounted = marker.current;
    if (
      activeOperation.current ||
      !mounted ||
      !quotes.length ||
      quotes.length !== selectedCount ||
      (target.destinationSessionId &&
        excludedSessionIds.has(target.destinationSessionId))
    )
      return;
    const key = JSON.stringify([
      source,
      identity,
      target.destinationSessionId,
      target.agentTargetId ?? target.targetId
    ]);
    const requestId = choices.current.get(key) ?? crypto.randomUUID();
    choices.current.set(key, requestId);
    activeOperation.current = requestId;
    setBusy(true);
    const isCurrent = () => marker.current === mounted && mounted.isConnected;
    try {
      const applied = await onHandoff(
        target,
        source,
        quotes.map((quote) => ({ ...quote, handoffBatchId: requestId })),
        requestId,
        isCurrent
      );
      if (applied === true) {
        choices.current.delete(key);
        onComplete();
      }
    } finally {
      activeOperation.current = null;
      setBusy(false);
    }
  }

  return (
    <span className="contents" ref={marker} key={markerKey}>
      <AgentHandoffMenu
        labels={{ ...labels, action: label, tooltip: label }}
        disabled={
          busy || quotes.length === 0 || quotes.length !== selectedCount
        }
        excludedSessionIds={excludedSessionIds}
        includeSourceDestination
        isolateTriggerEvents
        onSelect={(target) => void transfer(target)}
        showOwnershipLabels={showOwnershipLabels}
        targets={targets}
      />
    </span>
  );
}
