import type { AgentGUIComposerAppendRequest } from "@tutti-os/agent-gui";
import {
  isAgentComposerBatchReferenceValid,
  isAgentComposerReplyReferenceValid
} from "@tutti-os/agent-gui/composer-quote-reference";
import type { HandoffSharedSnapshot } from "@tutti-os/client-tuttid-ts";
import { desktopHandoffTargetSharedState } from "../../../../../../shared/agentHandoffSharedState.ts";
import type {
  IWorkspaceAgentActivityService,
  WorkspaceAgentHandoffBatchValidationInput
} from "../workspaceAgentActivityService.interface";
import {
  DESKTOP_HANDOFF_SHARED_SYNC_TIMEOUT_MS,
  syncDesktopHandoffSharedCommit,
  type DesktopHandoffSharedCommitSyncInput,
  type DesktopHandoffSharedCommitSyncResult
} from "./syncDesktopHandoffSharedCommit.ts";

export interface PrepareDesktopHandoffInput {
  agentTargetId: string;
  createNewHandoffSession?: boolean;
  destinationSessionId?: string;
  draftPrompt: string;
  draftQuote?: AgentGUIComposerAppendRequest["quote"];
  draftQuotes?: AgentGUIComposerAppendRequest["quotes"];
  handoffBatchRequestId?: string;
  isHandoffSourceCurrent?: () => boolean;
  sourceAgentSessionId: string;
  userProjectPath?: string | null;
  workspaceId: string;
}

export interface PrepareDesktopHandoffDependencies {
  service: Pick<
    IWorkspaceAgentActivityService,
    | "resolveHandoffSession"
    | "getHandoffShared"
    | "previewHandoffSharedCommit"
    | "recordHandoffSharedCommit"
  > & {
    getSnapshot(workspaceId: string): {
      sessions: readonly {
        agentSessionId: string;
        handoffGroupId?: string | null;
      }[];
    };
  };
  validateBatch?: (
    input: WorkspaceAgentHandoffBatchValidationInput
  ) => Promise<void>;
  syncSharedCommit?: (
    input: Parameters<typeof syncDesktopHandoffSharedCommit>[0]
  ) => Promise<DesktopHandoffSharedCommitSyncResult>;
}

export interface PreparedDesktopHandoff {
  draftQuote?: AgentGUIComposerAppendRequest["quote"];
  draftQuotes?: AgentGUIComposerAppendRequest["quotes"];
  agentSessionId: string;
  draftPrompt: string;
  sharedSnapshot: HandoffSharedSnapshot | null;
  sharedContextRefresh?:
    | "auto"
    | "existing-only"
    | "delivered"
    | "empty"
    | "keep";
  targetSharedState: "commit" | "materials" | "delivered" | "empty" | "failed";
}

export class DesktopHandoffReferenceError extends Error {
  readonly item?: number;

  constructor(item?: number) {
    super("handoff_reference_unavailable");
    this.item = item;
    this.name = "DesktopHandoffReferenceError";
  }
}

/**
 * One Handoff use case: resolve the exact destination, collect shared facts,
 * and preserve the exact user-selected content.
 */
export async function prepareDesktopHandoff(
  input: PrepareDesktopHandoffInput,
  dependencies: PrepareDesktopHandoffDependencies
): Promise<PreparedDesktopHandoff> {
  if (
    input.draftQuote?.replyReference &&
    !isAgentComposerReplyReferenceValid(input.draftQuote)
  ) {
    throw new DesktopHandoffReferenceError();
  }
  if (input.draftQuotes) {
    if (
      !input.draftQuotes.length ||
      input.draftQuote ||
      input.draftPrompt.trim() ||
      Boolean(input.destinationSessionId) ===
        Boolean(input.createNewHandoffSession) ||
      !input.handoffBatchRequestId ||
      !dependencies.validateBatch ||
      input.draftQuotes.some(
        (quote) =>
          !isAgentComposerBatchReferenceValid(quote) ||
          quote.handoffBatchId !== input.handoffBatchRequestId ||
          quote.source?.workspaceId !== input.workspaceId ||
          quote.source.agentSessionId === input.destinationSessionId
      )
    )
      throw new DesktopHandoffReferenceError();
    requireCurrentHandoffSource(input);
    await dependencies.validateBatch({
      workspaceId: input.workspaceId,
      sourceAgentSessionId: input.sourceAgentSessionId,
      agentTargetId: input.agentTargetId,
      destinationSessionId: input.destinationSessionId,
      draftQuotes: input.draftQuotes
    });
    requireCurrentHandoffSource(input);
  }
  const prefetch = startWholeSessionPreview(input, dependencies.service);
  try {
    return await resolveHandoffDraft(input, dependencies, prefetch?.preview);
  } finally {
    prefetch?.controller.abort();
  }
}

function startWholeSessionPreview(
  input: PrepareDesktopHandoffInput,
  service: PrepareDesktopHandoffDependencies["service"]
) {
  if (
    !input.createNewHandoffSession ||
    input.draftQuote ||
    input.draftQuotes ||
    !input.draftPrompt.trim()
  )
    return;
  // A pending reservation does not grant membership. Only overlap a read
  // for a live group. The daemon still validates membership and Git on write.
  const source = service
    .getSnapshot(input.workspaceId)
    .sessions.find((s) => s.agentSessionId === input.sourceAgentSessionId);
  if (!source?.handoffGroupId) return;
  const controller = new AbortController();
  const signal = AbortSignal.any([
    controller.signal,
    AbortSignal.timeout(DESKTOP_HANDOFF_SHARED_SYNC_TIMEOUT_MS)
  ]);
  const preview = service
    .previewHandoffSharedCommit(
      input.workspaceId,
      input.sourceAgentSessionId,
      signal
    )
    .catch(() => undefined);
  return { controller, preview };
}

async function resolveHandoffDraft(
  input: PrepareDesktopHandoffInput,
  dependencies: PrepareDesktopHandoffDependencies,
  preview: DesktopHandoffSharedCommitSyncInput["preview"]
): Promise<PreparedDesktopHandoff> {
  const agentSessionId = await dependencies.service.resolveHandoffSession({
    agentTargetId: input.agentTargetId,
    destinationSessionId: input.destinationSessionId,
    createRequestId: input.createNewHandoffSession
      ? (input.handoffBatchRequestId ?? crypto.randomUUID())
      : undefined,
    // A map anchor can be the destination when it was not checked. The
    // existing reservation endpoint expects a different member for this read.
    sourceAgentSessionId:
      input.destinationSessionId === input.sourceAgentSessionId &&
      input.draftQuotes?.[0]?.sessionReference
        ? input.draftQuotes[0].source!.agentSessionId
        : input.sourceAgentSessionId,
    userProjectPath: input.userProjectPath,
    workspaceId: input.workspaceId
  });
  if (input.draftQuotes) {
    requireCurrentHandoffSource(input);
    if (
      input.draftQuotes.some(
        (quote) => quote.source?.agentSessionId === agentSessionId
      )
    )
      throw new DesktopHandoffReferenceError();
  }
  if (
    input.createNewHandoffSession &&
    !input.draftQuotes &&
    !input.draftQuote &&
    !input.draftPrompt.trim()
  ) {
    return {
      agentSessionId,
      draftPrompt: "",
      sharedSnapshot: null,
      targetSharedState: "empty"
    };
  }
  const syncSharedCommit =
    dependencies.syncSharedCommit ?? syncDesktopHandoffSharedCommit;
  const sharedCommitSync = await syncSharedCommit({
    workspaceId: input.workspaceId,
    sourceAgentSessionId: input.sourceAgentSessionId,
    service: dependencies.service,
    preview
  });
  const targetSnapshot = await dependencies.service
    .getHandoffShared(
      input.workspaceId,
      input.sourceAgentSessionId,
      undefined,
      agentSessionId
    )
    .catch(() => undefined);
  const targetSharedState =
    targetSnapshot === undefined
      ? "failed"
      : desktopHandoffTargetSharedState(targetSnapshot);

  let sharedSnapshot: HandoffSharedSnapshot | null = null;
  let sharedContextRefresh:
    | PreparedDesktopHandoff["sharedContextRefresh"]
    | undefined;
  if (targetSharedState === "commit" || targetSharedState === "materials") {
    sharedSnapshot = targetSnapshot ?? null;
    sharedContextRefresh = "auto";
  } else if (targetSharedState === "delivered" && sharedCommitSync.snapshot) {
    sharedSnapshot = sharedCommitSync.snapshot;
    sharedContextRefresh = "delivered";
  } else if (targetSharedState === "failed") {
    if (sharedCommitSync.snapshot) {
      sharedSnapshot = sharedCommitSync.snapshot;
      sharedContextRefresh = "existing-only";
    } else {
      sharedContextRefresh = "keep";
    }
  } else if (targetSharedState === "empty") {
    sharedContextRefresh = "empty";
  }

  requireCurrentHandoffSource(input);
  return {
    agentSessionId,
    draftPrompt: input.draftPrompt.trim(),
    ...(input.draftQuotes ? { draftQuotes: input.draftQuotes } : {}),
    draftQuote: input.draftQuote,
    sharedSnapshot,
    ...(sharedContextRefresh ? { sharedContextRefresh } : {}),
    targetSharedState
  };
}

function requireCurrentHandoffSource(input: PrepareDesktopHandoffInput) {
  if (input.isHandoffSourceCurrent?.() === false) {
    throw new DesktopHandoffReferenceError();
  }
}

export class DesktopHandoffTargetCapabilityError extends Error {
  constructor() {
    super("handoff_target_cannot_read_references");
    this.name = "DesktopHandoffTargetCapabilityError";
  }
}
