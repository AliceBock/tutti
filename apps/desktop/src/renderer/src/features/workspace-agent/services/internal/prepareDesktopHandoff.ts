import type { AgentGUIComposerAppendRequest } from "@tutti-os/agent-gui";
import { isAgentComposerReplyReferenceValid } from "@tutti-os/agent-gui/composer-quote-reference";
import type { HandoffSharedSnapshot } from "@tutti-os/client-tuttid-ts";
import { desktopHandoffTargetSharedState } from "../../../../../../shared/agentHandoffSharedState.ts";
import type { IWorkspaceAgentActivityService } from "../workspaceAgentActivityService.interface";
import {
  syncDesktopHandoffSharedCommit,
  type DesktopHandoffSharedCommitSyncResult
} from "./syncDesktopHandoffSharedCommit.ts";

export interface PrepareDesktopHandoffInput {
  agentTargetId: string;
  createNewHandoffSession?: boolean;
  destinationSessionId?: string;
  draftPrompt: string;
  draftQuote?: AgentGUIComposerAppendRequest["quote"];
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
  >;
  syncSharedCommit?: (
    input: Parameters<typeof syncDesktopHandoffSharedCommit>[0]
  ) => Promise<DesktopHandoffSharedCommitSyncResult>;
}

export interface PreparedDesktopHandoff {
  draftQuote?: AgentGUIComposerAppendRequest["quote"];
  agentSessionId: string;
  draftPrompt: string;
  sharedSnapshot: HandoffSharedSnapshot | null;
  sharedContextRefresh?:
    | "auto"
    | "existing-only"
    | "delivered"
    | "empty"
    | "keep";
  targetSharedState: "commit" | "delivered" | "empty" | "failed";
}

export class DesktopHandoffReferenceError extends Error {
  constructor() {
    super("handoff_reference_unavailable");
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
  const agentSessionId = await dependencies.service.resolveHandoffSession({
    agentTargetId: input.agentTargetId,
    destinationSessionId: input.destinationSessionId,
    createRequestId: input.createNewHandoffSession
      ? crypto.randomUUID()
      : undefined,
    sourceAgentSessionId: input.sourceAgentSessionId,
    userProjectPath: input.userProjectPath,
    workspaceId: input.workspaceId
  });
  if (
    input.createNewHandoffSession &&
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
    service: dependencies.service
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
  if (targetSharedState === "commit") {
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

  return {
    agentSessionId,
    draftPrompt: input.draftPrompt.trim(),
    draftQuote: input.draftQuote,
    sharedSnapshot,
    ...(sharedContextRefresh ? { sharedContextRefresh } : {}),
    targetSharedState
  };
}
