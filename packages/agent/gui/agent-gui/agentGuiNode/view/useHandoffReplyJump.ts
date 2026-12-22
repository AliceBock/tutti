import { useEffect, useRef, type RefObject } from "react";
import type { AgentConversationVM } from "../../../shared/agentConversation/contracts/agentConversationVM";
import type { AgentTranscriptVirtualScrollController } from "../../../shared/agentConversation/components/AgentTranscriptView";
import { scrollTranscriptRowIntoView } from "../../../shared/agentConversation/components/AgentMessageLocatorRail";
import type { AgentGUIDetailViewModel } from "../model/agentGuiNodeTypes";
import { useStableEventCallback } from "./agentGUIViewUtils";

export interface HandoffJump {
  sessionId: string;
  turnId: string;
  messageId: string;
}

// Load only the selected session. Stop when a page cannot advance or the link leaves scope.
export function useHandoffReplyJump(input: {
  jump?: HandoffJump;
  conversation: AgentConversationVM | null | undefined;
  detail: Pick<
    AgentGUIDetailViewModel,
    | "hasOlderMessages"
    | "isLoadingOlderMessages"
    | "isLoadingMessages"
    | "availability"
  >;
  timeline: RefObject<HTMLElement | null>;
  controller: RefObject<AgentTranscriptVirtualScrollController | null>;
  loadOlder: () => void;
  detach: () => void;
  unavailable: () => void;
}) {
  const { jump, conversation, detail, timeline, controller } = input;
  const rows = conversation?.rows;
  const sessionId = jump
    ? conversation?.sourceDetail.session.agentSessionId
    : undefined;
  const completed = useRef<HandoffJump | null>(null);
  const lastPage = useRef<{ jump: HandoffJump; first?: string } | null>(null);
  const fail = useStableEventCallback(input.unavailable);
  const detach = useStableEventCallback(input.detach);
  const load = useStableEventCallback(input.loadOlder);
  useEffect(() => {
    if (!jump) {
      completed.current = null;
      lastPage.current = null;
      return;
    }
    if (completed.current === jump) return;
    function unavailable() {
      completed.current = jump!;
      fail();
    }
    if (
      detail.availability === "not_found" ||
      detail.availability === "error"
    ) {
      unavailable();
      return;
    }
    if (
      sessionId !== jump.sessionId ||
      !rows ||
      detail.isLoadingMessages ||
      detail.isLoadingOlderMessages ||
      detail.availability === "loading"
    )
      return;
    const match = rows.some(
      (row) =>
        row.kind === "message" &&
        row.turnId === jump.turnId &&
        row.messages.some(
          (m) =>
            m.turnId === jump.turnId &&
            (row.speaker === "user" || m.isTurnFinalText) &&
            (m.sourceTimelineItems?.some(
              (item) =>
                item.itemType === "message." + row.speaker &&
                item.persistedMessageId === jump.messageId &&
                item.turnId === jump.turnId
            ) ||
              (row.speaker === "assistant" && m.id === jump.messageId))
        )
    );
    if (!match) {
      if (
        !detail.hasOlderMessages ||
        (lastPage.current?.jump === jump &&
          lastPage.current.first === rows[0]?.id)
      ) {
        unavailable();
        return;
      }
      lastPage.current = { jump, first: rows[0]?.id };
      load();
      return;
    }
    const element = timeline.current;
    if (!element) return;
    detach();
    function reveal(parent: HTMLElement) {
      const target = Array.from(
        parent.querySelectorAll<HTMLElement>("[data-handoff-message]")
      ).find(
        (node) =>
          node.dataset.handoffMessage === jump?.messageId &&
          node.dataset.handoffTurn === jump?.turnId
      );
      if (!target) return false;
      completed.current = jump!;
      scrollTranscriptRowIntoView(target, parent);
      target.animate?.(
        [
          { backgroundColor: "var(--ah-highlight)" },
          { backgroundColor: "transparent" }
        ],
        { duration: 2500 }
      );
      return true;
    }
    if (reveal(element)) return;
    const virtual = controller.current;
    if (
      !virtual?.enabled ||
      virtual.agentSessionId !== sessionId ||
      !virtual.scrollToTurn
    ) {
      unavailable();
      return;
    }
    const observer = new MutationObserver(() => {
      if (reveal(element)) observer.disconnect();
    });
    observer.observe(element, { subtree: true, childList: true });
    virtual.scrollToTurn(jump.turnId);
    return () => observer.disconnect();
  }, [
    jump,
    sessionId,
    rows,
    detail.availability,
    detail.hasOlderMessages,
    detail.isLoadingOlderMessages,
    detail.isLoadingMessages,
    timeline,
    controller,
    fail,
    detach,
    load
  ]);
}
