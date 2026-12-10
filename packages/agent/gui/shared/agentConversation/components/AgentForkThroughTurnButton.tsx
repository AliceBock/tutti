import { GitFork, LoaderCircle, Undo2 } from "lucide-react";
import {
  providerForkBindingAllowsAttempt,
  type AgentActivityTurn
} from "@tutti-os/agent-activity-core";
import type { AgentConversationVM } from "../contracts/agentConversationVM";
import type { JSX } from "react";
import { translate } from "../../../i18n/index";
import { CanvasNodeGhostIconButton } from "../../../contexts/workspace/presentation/renderer/components/shared/CanvasNodeGhostIconButton";
import styles from "../../../agent-gui/agentGuiNode/AgentGUIConversation.styles";

function AgentForkThroughTurnButton({
  pending = false,
  revealOnMessageHover = true,
  rewind = false,
  inPlace = false,
  onFork
}: {
  pending?: boolean;
  revealOnMessageHover?: boolean;
  rewind?: boolean;
  inPlace?: boolean;
  onFork: () => void;
}): JSX.Element {
  const label = translate(
    inPlace
      ? pending
        ? "agentHost.agentGui.rewindInPlacePending"
        : "agentHost.agentGui.rewindInPlace"
      : rewind
        ? pending
          ? "agentHost.agentGui.rewindBeforeTurnPending"
          : "agentHost.agentGui.rewindBeforeTurn"
        : pending
          ? "agentHost.agentGui.forkThroughTurnPending"
          : "agentHost.agentGui.forkThroughTurn"
  );
  const Icon = rewind ? Undo2 : GitFork;
  return (
    <CanvasNodeGhostIconButton
      className={
        revealOnMessageHover
          ? styles.messageCopyButton
          : "static h-[22px] min-h-[22px] w-[22px] min-w-[22px] rounded-[5px]"
      }
      aria-busy={pending || undefined}
      aria-label={label}
      title={rewind ? label : undefined}
      aria-live="polite"
      data-pending={pending || undefined}
      disabled={pending}
      onClick={onFork}
    >
      {pending ? (
        <LoaderCircle
          width={14}
          height={14}
          className="animate-spin motion-reduce:animate-none"
          aria-hidden="true"
        />
      ) : (
        <Icon width={14} height={14} aria-hidden="true" />
      )}
    </CanvasNodeGhostIconButton>
  );
}

function AgentForkThroughTurnFooter({
  pending,
  onFork
}: {
  pending?: boolean;
  onFork: () => void;
}): JSX.Element {
  return (
    <div
      className="mt-1 flex min-h-[26px] items-center"
      data-agent-turn-footer="true"
    >
      <AgentForkThroughTurnButton
        pending={pending}
        revealOnMessageHover={false}
        onFork={onFork}
      />
    </div>
  );
}

export function createAgentTranscriptForkActions({
  session,
  canonicalTurns,
  canonicalTurnById,
  displayRows,
  pendingTurnIds,
  onFork
}: {
  session: AgentConversationVM["sourceDetail"]["session"];
  canonicalTurns: AgentConversationVM["sourceDetail"]["sessionTurns"];
  canonicalTurnById: ReadonlyMap<string, AgentActivityTurn>;
  displayRows: Readonly<AgentConversationVM["rows"]>;
  pendingTurnIds: readonly string[];
  onFork?: (turnId: string, rewindInPlace?: boolean) => void;
}) {
  const enabled = Boolean(
    onFork &&
    session.kind === "root" &&
    session.lifecycleCapabilities.forkThroughTurn
  );
  const rewindBoundaryByRowIndex = new Map<number, string>();
  if (enabled && canonicalTurns) {
    const previousTurnById = new Map(
      canonicalTurns.map((turn, index) => [
        turn.turnId,
        canonicalTurns[index - 1]
      ])
    );
    displayRows.forEach((row, index) => {
      if (row.kind !== "message" || row.speaker !== "user") {
        return;
      }
      const previousTurn = previousTurnById.get(row.turnId);
      // Rewind works at the start of a Turn, even if it has multiple user rows.
      previousTurnById.delete(row.turnId);
      if (previousTurn) {
        rewindBoundaryByRowIndex.set(index, previousTurn.turnId);
      }
    });
  }

  function resolveAction(turnId: string | null | undefined, inPlace = false) {
    if (!enabled || !onFork || !turnId) {
      return null;
    }
    const turn = canonicalTurnById.get(turnId);
    if (turn?.phase !== "settled" || !providerForkBindingAllowsAttempt(turn)) {
      return null;
    }
    return {
      pending: pendingTurnIds.includes(turnId),
      onFork: () => (inPlace ? onFork(turnId, true) : onFork(turnId))
    };
  }

  return {
    renderThroughTurn(turnId: string | null, footerRowIndex: number | null) {
      const action = resolveAction(turnId);
      if (!action) return null;
      return footerRowIndex === null ? (
        <AgentForkThroughTurnFooter {...action} />
      ) : (
        <AgentForkThroughTurnButton {...action} />
      );
    },
    renderRewindBeforePrompt(rowIndex: number) {
      const inPlace = session.lifecycleCapabilities.rewindInPlace === true;
      const action = resolveAction(
        rewindBoundaryByRowIndex.get(rowIndex),
        inPlace
      );
      return action ? (
        <AgentForkThroughTurnButton {...action} rewind inPlace={inPlace} />
      ) : null;
    }
  };
}
