import { Button, MenuSurface } from "@tutti-os/ui-system";
import { useMemo } from "react";
import { createPortal } from "react-dom";
import type { AgentGUIAgentTarget } from "../../../types";
import {
  AgentHandoffMenu,
  type AgentHandoffMenuLabels
} from "../composer/AgentHandoffMenu";
import {
  useAgentHandoffDestinations,
  type AgentHandoffTarget
} from "../composer/agentHandoffDestinations";
import { filterAgentHandoffTargets } from "../composer/handoffTargetPresentation";

export interface AgentGUITextSelectionSnapshot {
  agentSessionId?: string | null;
  left: number;
  text: string;
  top: number;
}

export function activeAgentGUITextSelection(
  snapshot: AgentGUITextSelectionSnapshot | null,
  activeAgentSessionId: string | null | undefined
): AgentGUITextSelectionSnapshot | null {
  if (!snapshot) return null;
  return snapshot.agentSessionId === (activeAgentSessionId ?? null)
    ? snapshot
    : null;
}

export interface AgentGUITextSelectionHandoff {
  labels: AgentHandoffMenuLabels;
  onSelect: (
    target: AgentHandoffTarget,
    text: string,
    sourceAgentSessionId: string | null
  ) => void;
  showOwnershipLabels?: boolean;
  sourceTarget: AgentGUIAgentTarget | null;
  targets: readonly AgentGUIAgentTarget[];
}

export function readAgentGUITextSelection(
  root: HTMLElement
): AgentGUITextSelectionSnapshot | null {
  const ownerDocument = root.ownerDocument;
  const selection = ownerDocument.getSelection();
  if (
    !selection ||
    selection.isCollapsed ||
    selection.rangeCount === 0 ||
    !selection.anchorNode ||
    !selection.focusNode ||
    !root.contains(selection.anchorNode) ||
    !root.contains(selection.focusNode)
  ) {
    return null;
  }
  const text = selection.toString().trim();
  if (!text) return null;
  const rect = selection.getRangeAt(0).getBoundingClientRect();
  if (rect.width <= 0 && rect.height <= 0) return null;
  const viewportWidth = ownerDocument.defaultView?.innerWidth ?? 0;
  const center = rect.left + rect.width / 2;
  return {
    left: Math.min(Math.max(center, 132), Math.max(132, viewportWidth - 132)),
    text,
    top: Math.max(48, rect.top - 8)
  };
}

export function AgentGUITextSelectionActions({
  labels,
  snapshot,
  portalTarget,
  handoff,
  onAddToConversation,
  onAskInSide,
  onDismiss
}: {
  labels: { addToConversation: string; askInSide: string };
  snapshot: AgentGUITextSelectionSnapshot;
  portalTarget: HTMLElement;
  handoff?: AgentGUITextSelectionHandoff | null;
  onAddToConversation: (text: string) => void;
  onAskInSide?: (text: string) => void;
  onDismiss: () => void;
}): React.JSX.Element {
  const chooseDestination = useAgentHandoffDestinations() !== null;
  const handoffTargets = useMemo(
    () =>
      handoff
        ? filterAgentHandoffTargets(
            handoff.targets,
            handoff.sourceTarget,
            chooseDestination
          )
        : [],
    [chooseDestination, handoff]
  );
  const run = (action: (text: string) => void) => {
    onDismiss();
    portalTarget.ownerDocument.getSelection()?.removeAllRanges();
    action(snapshot.text);
  };
  const dismissSelection = () => {
    onDismiss();
    portalTarget.ownerDocument.getSelection()?.removeAllRanges();
  };

  return createPortal(
    <MenuSurface
      role="toolbar"
      aria-label={labels.addToConversation}
      className="nodrag fixed flex-row -translate-x-1/2 -translate-y-full gap-0 overflow-hidden rounded-xl p-0 text-[14px] font-medium shadow-[var(--tsh-shell-shadow)] [-webkit-app-region:no-drag]"
      data-testid="agent-gui-text-selection-actions"
      style={{
        left: snapshot.left,
        top: snapshot.top,
        zIndex: "var(--z-popover)"
      }}
      onPointerDown={(event) => event.preventDefault()}
    >
      <Button
        type="button"
        variant="ghost"
        size="lg"
        className="h-10 rounded-none px-4 text-[14px] font-medium"
        onClick={() => run(onAddToConversation)}
      >
        {labels.addToConversation}
      </Button>
      {onAskInSide ? (
        <Button
          type="button"
          variant="ghost"
          size="lg"
          className="h-10 rounded-none border-0 border-l border-[var(--border-1)] px-4 text-[14px] font-medium"
          onClick={() => run(onAskInSide)}
        >
          {labels.askInSide}
        </Button>
      ) : null}
      {handoff && handoffTargets.length > 0 ? (
        <span className="border-0 border-l border-[var(--border-1)]">
          <AgentHandoffMenu
            isolateTriggerEvents
            labels={handoff.labels}
            onOpenChange={(open) => {
              if (!open) dismissSelection();
            }}
            onSelect={(target) => {
              dismissSelection();
              handoff.onSelect(
                target,
                snapshot.text,
                snapshot.agentSessionId ?? null
              );
            }}
            showOwnershipLabels={handoff.showOwnershipLabels}
            targets={handoffTargets}
            triggerClassName="h-10 rounded-none px-4 text-[14px] font-medium"
          />
        </span>
      ) : null}
    </MenuSurface>,
    portalTarget
  );
}
