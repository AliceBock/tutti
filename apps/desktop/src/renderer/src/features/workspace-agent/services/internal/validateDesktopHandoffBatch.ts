import type { TuttidClient } from "@tutti-os/client-tuttid-ts";
import {
  DesktopHandoffReferenceError,
  DesktopHandoffTargetCapabilityError
} from "./prepareDesktopHandoff.ts";

import type { WorkspaceAgentHandoffBatchValidationInput } from "../workspaceAgentActivityService.interface.ts";

type Client = Pick<
  TuttidClient,
  | "getWorkspaceAgentSession"
  | "listAgentTargets"
  | "listAgentSessionHandoffDestinations"
  | "listWorkspaceAgentSessionMessages"
>;

/** Preflight the chosen references without writing or changing the active session. */
export async function validateDesktopHandoffBatch(
  client: Client,
  input: WorkspaceAgentHandoffBatchValidationInput
): Promise<void> {
  const {
    agentTargetId,
    destinationSessionId,
    draftQuotes,
    sourceAgentSessionId,
    workspaceId
  } = input;
  const isSessionBatch = Boolean(draftQuotes[0]?.sessionReference);
  const [targets, source, members, destination] = await Promise.all([
    client.listAgentTargets(),
    client
      .getWorkspaceAgentSession(
        workspaceId,
        sourceAgentSessionId,
        "messageHydration"
      )
      .catch(() => {
        throw new DesktopHandoffReferenceError();
      }),
    isSessionBatch
      ? client
          .listAgentSessionHandoffDestinations(
            workspaceId,
            sourceAgentSessionId,
            true
          )
          .catch(() => {
            throw new DesktopHandoffReferenceError();
          })
      : undefined,
    destinationSessionId
      ? client
          .getWorkspaceAgentSession(
            workspaceId,
            destinationSessionId,
            "messageHydration"
          )
          .catch(() => {
            throw new DesktopHandoffTargetCapabilityError();
          })
      : undefined
  ]);
  // References are read by the local daemon's CLI. Only a launch target
  // registered with this daemon can read the source workspace.
  if (
    !targets.targets.some(
      (target) => target.id === agentTargetId && target.enabled
    ) ||
    (destination &&
      (destination.session.id !== destinationSessionId ||
        destination.session.agentTargetId !== agentTargetId ||
        !destination.session.visible))
  ) {
    throw new DesktopHandoffTargetCapabilityError();
  }
  if (source.session.id !== sourceAgentSessionId || !source.session.visible)
    throw new DesktopHandoffReferenceError();

  for (const [index, quote] of draftQuotes.entries()) {
    const refSource = quote.source!;
    const id = refSource.agentSessionId;
    const unavailable = () => new DesktopHandoffReferenceError(index + 1);
    if (
      destinationSessionId === id ||
      Boolean(quote.sessionReference) !== isSessionBatch
    )
      throw unavailable();
    if (isSessionBatch) {
      if (!members?.some((member) => member.agentSessionId === id))
        throw unavailable();
      if (id === sourceAgentSessionId) continue;
      const referenced = await client
        .getWorkspaceAgentSession(workspaceId, id, "messageHydration")
        .catch(() => {
          throw unavailable();
        });
      if (
        referenced.session.id !== id ||
        !referenced.session.visible ||
        !source.session.handoffGroupId ||
        referenced.session.handoffGroupId !== source.session.handoffGroupId
      )
        throw unavailable();
      continue;
    }
    if (id !== sourceAgentSessionId) throw unavailable();
    const { turnId, messageId, author } = quote.replyReference!;
    const found = await client
      .listWorkspaceAgentSessionMessages(workspaceId, id, {
        turnId,
        messageId,
        messageAuthor: author,
        limit: 1
      })
      .catch(() => {
        throw unavailable();
      });
    const message = found.messages[0];
    if (
      found.agentSessionId !== id ||
      found.hasMore ||
      found.messages.length !== 1 ||
      !message ||
      message.agentSessionId !== id ||
      message.turnId !== turnId ||
      message.messageId !== messageId ||
      message.role !== author ||
      (message.kind !== "text" &&
        !(
          author === "assistant" &&
          message.semantics?.userVisibleAssistantResponse
        )) ||
      (author === "assistant" && message.status !== "completed")
    )
      throw unavailable();
  }
}
