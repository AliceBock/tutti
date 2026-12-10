import {
  createAgentActivityEphemeralConversationProjector,
  type AgentActivityEphemeralConversationProjection,
  type AgentActivityEphemeralConversationProjector,
  type AgentActivityInteraction
} from "@tutti-os/agent-activity-core";
import type { AgentSideUpdatedPayloadV1 } from "@tutti-os/event-protocol";
import { normalizeAgentSideConversationEvent } from "./agentSideConversationProjection.ts";
import type {
  AgentSideCapabilities,
  AgentSideConversationRuntime,
  AgentSideConversationSnapshot,
  AgentSideConversationState,
  AgentSideInteraction
} from "./agentSideConversationRuntime";

export type { AgentSideConversationRuntime } from "./agentSideConversationRuntime";

export interface AgentSideConversationTransport {
  resolveCapabilities(
    workspaceId: string,
    sourceAgentSessionId: string
  ): Promise<AgentSideCapabilities>;
  open(input: {
    workspaceId: string;
    sourceAgentSessionId: string;
    sideAgentSessionId: string;
    requestId: string;
    model?: string;
  }): Promise<{ status: string; model?: string }>;
  updateModel?(input: {
    workspaceId: string;
    sideAgentSessionId: string;
    model: string;
  }): Promise<{ model: string }>;
  send(input: {
    workspaceId: string;
    sideAgentSessionId: string;
    turnId: string;
    clientSubmitId: string;
    content: Parameters<AgentSideConversationRuntime["send"]>[0]["content"];
    displayPrompt?: string;
  }): Promise<void>;
  cancel(input: {
    workspaceId: string;
    sideAgentSessionId: string;
    turnId: string;
  }): Promise<void>;
  respond(
    input: Parameters<AgentSideConversationRuntime["respond"]>[0]
  ): Promise<void>;
  close(input: {
    workspaceId: string;
    sideAgentSessionId: string;
  }): Promise<void>;
  subscribe(
    listener: (event: AgentSideConversationStreamEvent) => void
  ): () => void;
  subscribeConnectionState(
    listener: (
      state: "connected" | "connecting" | "disconnected" | "disposed"
    ) => void
  ): () => void;
  getConnectionState():
    | "connected"
    | "connecting"
    | "disconnected"
    | "disposed";
}

export type AgentSideConversationStreamEvent = AgentSideUpdatedPayloadV1;

function sideOperationReason(error: unknown): string | undefined {
  return error instanceof Error &&
    "reason" in error &&
    typeof error.reason === "string"
    ? error.reason
    : undefined;
}

function expiredSide(reason: string | undefined): boolean {
  return reason === "agent_side_conversation_expired";
}

function newId(): string {
  return (
    globalThis.crypto?.randomUUID?.() ??
    `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
  );
}

function interactionFromProjection(
  interaction: AgentActivityInteraction | null
): AgentSideInteraction | null {
  if (!interaction || interaction.status !== "pending") return null;
  const rawActions = Array.isArray(interaction.metadata?.actions)
    ? interaction.metadata.actions
    : [];
  return {
    requestId: interaction.requestId,
    turnId: interaction.turnId,
    kind: interaction.kind,
    toolName: interaction.toolName ?? null,
    input: interaction.input ?? {},
    actions: rawActions.flatMap((rawAction) => {
      if (!rawAction || typeof rawAction !== "object") return [];
      const action = rawAction as Record<string, unknown>;
      const id = typeof action.id === "string" ? action.id : "";
      if (!id) return [];
      return [
        {
          id,
          label: typeof action.label === "string" ? action.label : id,
          semantic: typeof action.semantic === "string" ? action.semantic : ""
        }
      ];
    })
  };
}

function stateFromProjection(
  current: AgentSideConversationState,
  projection: AgentActivityEphemeralConversationProjection
): AgentSideConversationState {
  const session = projection.activitySnapshot.sessions[0] ?? null;
  const pendingInteraction =
    session?.pendingInteractions.at(-1) ??
    projection.interactions.findLast(
      (interaction) => interaction.status === "pending"
    ) ??
    null;
  return {
    ...current,
    status: projection.expired
      ? "expired"
      : current.status === "opening" ||
          current.status === "closing" ||
          current.status === "error"
        ? current.status
        : session?.activeTurnId
          ? "running"
          : "idle",
    activeTurnId: projection.expired ? null : (session?.activeTurnId ?? null),
    projection,
    pendingInteraction: interactionFromProjection(pendingInteraction),
    sequence: projection.sequence
  };
}

export function createAgentSideConversationRuntime(
  transport: AgentSideConversationTransport
): AgentSideConversationRuntime & { dispose(): void } {
  const emptySnapshots = new Map<string, AgentSideConversationSnapshot>();
  const emptySnapshot = (workspaceId: string) => {
    let snapshot = emptySnapshots.get(workspaceId);
    if (!snapshot) {
      snapshot = { workspaceId, active: null };
      emptySnapshots.set(workspaceId, snapshot);
    }
    return snapshot;
  };
  const snapshots = new Map<string, AgentSideConversationSnapshot>();
  const keyForSource = (workspaceId: string, sourceAgentSessionId: string) =>
    JSON.stringify([workspaceId, sourceAgentSessionId]);
  const findSide = (workspaceId: string, sideAgentSessionId: string) =>
    Array.from(snapshots.values()).find(
      (entry) =>
        entry.workspaceId === workspaceId &&
        entry.active?.sideAgentSessionId === sideAgentSessionId
    )?.active;
  const projectors = new Map<
    string,
    AgentActivityEphemeralConversationProjector
  >();
  const completions = new Map<
    string,
    { turnId: string; onCompleted: () => void }
  >();
  const pendingCloses = new Map<
    string,
    { workspaceId: string; sideAgentSessionId: string }
  >();
  const listeners = new Map<string, Set<() => void>>();
  const notify = (workspaceId: string) => {
    for (const listener of listeners.get(workspaceId) ?? []) listener();
  };
  const setActive = (
    workspaceId: string,
    sourceAgentSessionId: string,
    active: AgentSideConversationState | null
  ) => {
    const key = keyForSource(workspaceId, sourceAgentSessionId);
    if (active) snapshots.set(key, { workspaceId, active });
    else snapshots.delete(key);
    notify(workspaceId);
  };
  const closeWithTombstone = async (
    key: string,
    closeIdentity: { workspaceId: string; sideAgentSessionId: string }
  ) => {
    pendingCloses.set(key, closeIdentity);
    await transport.close(closeIdentity);
    if (pendingCloses.get(key) === closeIdentity) pendingCloses.delete(key);
  };
  const expireAndClose = (
    workspaceId: string,
    active: AgentSideConversationState
  ) => {
    const closeIdentity = {
      workspaceId,
      sideAgentSessionId: active.sideAgentSessionId
    };
    projectors.delete(active.sideAgentSessionId);
    completions.delete(active.sideAgentSessionId);
    setActive(workspaceId, active.sourceAgentSessionId, null);
    const key = keyForSource(workspaceId, active.sourceAgentSessionId);
    void closeWithTombstone(key, closeIdentity).catch(() => {});
  };
  const handleEvent = (event: AgentSideConversationStreamEvent) => {
    const active = snapshots.get(
      keyForSource(event.workspaceId, event.sourceAgentSessionId)
    )?.active;
    if (!active || active.sideAgentSessionId !== event.sideAgentSessionId) {
      const mismatched = findSide(event.workspaceId, event.sideAgentSessionId);
      if (mismatched) expireAndClose(event.workspaceId, mismatched);
      return;
    }
    const projector = projectors.get(active.sideAgentSessionId);
    if (!projector) {
      expireAndClose(event.workspaceId, active);
      return;
    }
    const result = projector.apply(normalizeAgentSideConversationEvent(event));
    if (result.expired) {
      expireAndClose(event.workspaceId, active);
      return;
    }
    if (!result.applied) return;
    const next = stateFromProjection(active, projector.getSnapshot());
    const finishedTurn =
      next.activeTurnId === null && active.activeTurnId
        ? next.projection.sessionTurns.find(
            (turn) => turn.turnId === active.activeTurnId
          )
        : undefined;
    if (finishedTurn?.outcome === "failed") {
      const code = finishedTurn.error?.code;
      next.error =
        code === "provider_model_not_found" || code === "model_not_available"
          ? "side_model_rejected"
          : "side_turn_failed";
    } else if (finishedTurn && next.error === "side_send_unconfirmed") {
      next.error = null;
    }
    const callback = completions.get(active.sideAgentSessionId);
    if (finishedTurn?.outcome && callback?.turnId === finishedTurn.turnId) {
      completions.delete(active.sideAgentSessionId);
      if (finishedTurn.outcome === "completed") callback.onCompleted();
    }
    setActive(event.workspaceId, active.sourceAgentSessionId, next);
  };
  const handleConnectionState = (
    state: "connected" | "connecting" | "disconnected" | "disposed"
  ) => {
    if (state !== "disconnected" && state !== "disposed") return;
    for (const { workspaceId, active } of snapshots.values()) {
      if (active) expireAndClose(workspaceId, active);
    }
  };
  let eventUnsubscribe: (() => void) | null = null;
  let connectionUnsubscribe: (() => void) | null = null;
  let connectionState = transport.getConnectionState();
  const ensureTransportSubscriptions = () => {
    if (eventUnsubscribe) return;
    connectionState = transport.getConnectionState();
    eventUnsubscribe = transport.subscribe(handleEvent);
    connectionUnsubscribe = transport.subscribeConnectionState((state) => {
      connectionState = state;
      handleConnectionState(state);
    });
    connectionState = transport.getConnectionState();
    handleConnectionState(connectionState);
  };
  const releaseTransportSubscriptionsIfUnused = () => {
    const hasListeners = [...listeners.values()].some(
      (workspaceListeners) => workspaceListeners.size > 0
    );
    if (hasListeners || snapshots.size > 0) return;
    eventUnsubscribe?.();
    connectionUnsubscribe?.();
    eventUnsubscribe = null;
    connectionUnsubscribe = null;
  };

  return {
    resolveCapabilities: ({ workspaceId, sourceAgentSessionId }) =>
      transport.resolveCapabilities(workspaceId, sourceAgentSessionId),
    async open({ workspaceId, sourceAgentSessionId, provider, cwd, model }) {
      ensureTransportSubscriptions();
      connectionState = transport.getConnectionState();
      if (connectionState !== "connected") {
        releaseTransportSubscriptionsIfUnused();
        throw new Error("event_stream_unavailable");
      }
      const key = keyForSource(workspaceId, sourceAgentSessionId);
      const existingActive = snapshots.get(key)?.active;
      if (existingActive) {
        const failedClose = pendingCloses.get(key);
        if (
          existingActive.status === "error" &&
          existingActive.error === "side_close_failed" &&
          failedClose?.sideAgentSessionId === existingActive.sideAgentSessionId
        ) {
          await closeWithTombstone(key, failedClose);
          projectors.delete(existingActive.sideAgentSessionId);
          setActive(workspaceId, sourceAgentSessionId, null);
        } else {
          throw new Error("A Side conversation is already active.");
        }
      }
      const pendingClose = pendingCloses.get(key);
      if (pendingClose) {
        await transport.close(pendingClose);
        pendingCloses.delete(key);
      }
      connectionState = transport.getConnectionState();
      if (connectionState !== "connected") {
        releaseTransportSubscriptionsIfUnused();
        throw new Error("event_stream_unavailable");
      }
      const sideAgentSessionId = newId();
      const projector = createAgentActivityEphemeralConversationProjector({
        workspaceId,
        agentSessionId: sideAgentSessionId,
        sourceAgentSessionId,
        provider: provider?.trim() || "unknown",
        cwd: cwd?.trim() || null
      });
      projectors.set(sideAgentSessionId, projector);
      const state: AgentSideConversationState = {
        workspaceId,
        sourceAgentSessionId,
        sideAgentSessionId,
        status: "opening",
        activeTurnId: null,
        projection: projector.getSnapshot(),
        pendingInteraction: null,
        error: null,
        sequence: 0
      };
      setActive(workspaceId, sourceAgentSessionId, state);
      try {
        const result = await transport.open({
          workspaceId,
          sourceAgentSessionId,
          sideAgentSessionId,
          requestId: newId(),
          ...(model ? { model } : {})
        });
        const current = snapshots.get(key)?.active;
        if (!current || current.sideAgentSessionId !== sideAgentSessionId) {
          projectors.delete(sideAgentSessionId);
          await closeWithTombstone(key, { workspaceId, sideAgentSessionId });
          throw new Error("Side conversation identity changed while opening.");
        }
        const opened: AgentSideConversationState = {
          ...stateFromProjection(current, projector.getSnapshot()),
          model: result.model ?? model ?? "",
          status: projector.getSnapshot().activitySnapshot.sessions[0]
            ?.activeTurnId
            ? "running"
            : "idle",
          error: null
        };
        setActive(workspaceId, sourceAgentSessionId, opened);
        return opened;
      } catch (error) {
        const current = snapshots.get(key)?.active;
        if (
          current?.sideAgentSessionId === sideAgentSessionId &&
          current.status === "opening"
        ) {
          setActive(workspaceId, sourceAgentSessionId, {
            ...current,
            status: "error",
            error: "side_open_failed"
          });
        }
        throw error;
      }
    },
    ...(transport.updateModel
      ? {
          async updateModel(input: {
            workspaceId: string;
            sideAgentSessionId: string;
            model: string;
          }) {
            const active = findSide(
              input.workspaceId,
              input.sideAgentSessionId
            );
            if (
              !active ||
              active.status !== "idle" ||
              active.activeTurnId ||
              active.modelUpdating
            ) {
              throw new Error("Side is not ready to change models.");
            }
            const publish = (state: AgentSideConversationState) =>
              setActive(input.workspaceId, active.sourceAgentSessionId, state);
            publish({ ...active, modelUpdating: true, error: null });
            try {
              const updated = await transport.updateModel!(input);
              const latest = findSide(
                input.workspaceId,
                input.sideAgentSessionId
              );
              if (latest?.status === "idle")
                publish({
                  ...latest,
                  model: updated.model,
                  modelUpdating: false
                });
            } catch (error) {
              const latest = findSide(
                input.workspaceId,
                input.sideAgentSessionId
              );
              const reason = sideOperationReason(error);
              if (latest?.status === "idle")
                publish({
                  ...latest,
                  modelUpdating: false,
                  status: expiredSide(reason) ? "expired" : "idle",
                  error:
                    reason === "agent_side_model_requires_reopen"
                      ? "side_model_requires_reopen"
                      : expiredSide(reason)
                        ? "side_expired"
                        : "side_model_update_failed"
                });
              throw error;
            }
          }
        }
      : {}),
    async send({ onCompleted, ...input }) {
      const turnId = newId();
      const active = findSide(input.workspaceId, input.sideAgentSessionId);
      const projector = active
        ? projectors.get(active.sideAgentSessionId)
        : null;
      if (
        !active ||
        active.sideAgentSessionId !== input.sideAgentSessionId ||
        !projector
      ) {
        throw new Error("Side conversation is not active.");
      }
      if (
        active.status !== "idle" ||
        active.activeTurnId ||
        active.modelUpdating
      ) {
        throw new Error("Side conversation is not ready for input.");
      }
      if (input.content.some((block) => block.type === "file")) {
        setActive(input.workspaceId, active.sourceAgentSessionId, {
          ...active,
          error: "content_unsupported"
        });
        throw new Error("content_unsupported");
      }
      const text =
        input.displayPrompt ??
        input.content
          .filter((block) => block.type === "text")
          .map((block) => block.text ?? "")
          .join("");
      if (onCompleted)
        completions.set(active.sideAgentSessionId, { turnId, onCompleted });
      projector.beginTurn({
        turnId,
        content: text,
        displayPrompt: input.displayPrompt
      });
      setActive(input.workspaceId, active.sourceAgentSessionId, {
        ...stateFromProjection(active, projector.getSnapshot()),
        status: "running",
        error: null
      });
      try {
        await transport.send({
          ...input,
          turnId,
          clientSubmitId: newId()
        });
      } catch (error) {
        const current = findSide(input.workspaceId, input.sideAgentSessionId);
        if (current?.status === "running" && current.activeTurnId === turnId) {
          const reason = sideOperationReason(error);
          const rejected = reason === "agent_side_send_rejected";
          const expired = expiredSide(reason);
          if (rejected || expired) {
            completions.delete(active.sideAgentSessionId);
            projector.failTurn({
              turnId,
              message: error instanceof Error ? error.message : null
            });
          }
          setActive(input.workspaceId, active.sourceAgentSessionId, {
            ...stateFromProjection(current, projector.getSnapshot()),
            status: rejected ? "idle" : expired ? "expired" : "running",
            error: rejected
              ? "side_turn_failed"
              : expired
                ? "side_expired"
                : "side_send_unconfirmed"
          });
        }
        throw error;
      }
    },
    async cancel(input) {
      const active = findSide(input.workspaceId, input.sideAgentSessionId);
      if (
        !active ||
        active.sideAgentSessionId !== input.sideAgentSessionId ||
        active.activeTurnId !== input.turnId
      ) {
        throw new Error("Side turn is not active.");
      }
      await transport.cancel(input);
    },
    async respond(input) {
      const active = findSide(input.workspaceId, input.sideAgentSessionId);
      if (
        !active ||
        active.sideAgentSessionId !== input.sideAgentSessionId ||
        active.pendingInteraction?.turnId !== input.turnId ||
        active.pendingInteraction.requestId !== input.requestId
      ) {
        throw new Error("Side interaction is not active.");
      }
      try {
        await transport.respond(input);
        const current = findSide(input.workspaceId, input.sideAgentSessionId);
        if (current && current.status !== "closing") {
          setActive(input.workspaceId, active.sourceAgentSessionId, {
            ...current,
            error: null
          });
        }
      } catch (error) {
        const current = findSide(input.workspaceId, input.sideAgentSessionId);
        if (current && current.status !== "closing") {
          setActive(input.workspaceId, active.sourceAgentSessionId, {
            ...current,
            error: "side_interaction_failed"
          });
        }
        throw error;
      }
    },
    async close(input) {
      const active = findSide(input.workspaceId, input.sideAgentSessionId);
      if (!active) return transport.close(input);
      const sourceId = active.sourceAgentSessionId;
      const key = keyForSource(input.workspaceId, sourceId);
      setActive(input.workspaceId, sourceId, {
        ...active,
        status: "closing",
        error: null
      });
      try {
        try {
          await closeWithTombstone(key, input);
        } catch (error) {
          if (!expiredSide(sideOperationReason(error))) throw error;
          pendingCloses.delete(key);
        }
        const current = findSide(input.workspaceId, input.sideAgentSessionId);
        if (current) {
          completions.delete(input.sideAgentSessionId);
          projectors.delete(input.sideAgentSessionId);
          setActive(input.workspaceId, sourceId, null);
        }
        releaseTransportSubscriptionsIfUnused();
      } catch (error) {
        const current = findSide(input.workspaceId, input.sideAgentSessionId);
        if (current) {
          setActive(input.workspaceId, sourceId, {
            ...current,
            status: "error",
            error: "side_close_failed"
          });
        }
        throw error;
      }
    },
    getSnapshot(workspaceId, sourceAgentSessionId) {
      return (
        snapshots.get(keyForSource(workspaceId, sourceAgentSessionId)) ??
        emptySnapshot(workspaceId)
      );
    },
    subscribe(workspaceId, listener) {
      ensureTransportSubscriptions();
      let workspaceListeners = listeners.get(workspaceId);
      if (!workspaceListeners) {
        workspaceListeners = new Set();
        listeners.set(workspaceId, workspaceListeners);
      }
      workspaceListeners.add(listener);
      return () => {
        workspaceListeners?.delete(listener);
        if (workspaceListeners?.size === 0) listeners.delete(workspaceId);
        releaseTransportSubscriptionsIfUnused();
      };
    },
    subscribeConnectionState: (listener) =>
      transport.subscribeConnectionState(listener),
    dispose() {
      eventUnsubscribe?.();
      connectionUnsubscribe?.();
      eventUnsubscribe = null;
      connectionUnsubscribe = null;
      for (const snapshot of snapshots.values()) {
        if (!snapshot.active) continue;
        void transport
          .close({
            workspaceId: snapshot.workspaceId,
            sideAgentSessionId: snapshot.active.sideAgentSessionId
          })
          .catch(() => {});
      }
      for (const pendingClose of pendingCloses.values()) {
        void transport.close(pendingClose).catch(() => {});
      }
      listeners.clear();
      snapshots.clear();
      projectors.clear();
      completions.clear();
      pendingCloses.clear();
    }
  };
}
