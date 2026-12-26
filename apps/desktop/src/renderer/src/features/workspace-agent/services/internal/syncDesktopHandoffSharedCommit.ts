import type {
  HandoffCommit,
  HandoffSharedSnapshot
} from "@tutti-os/client-tuttid-ts";
import type { IWorkspaceAgentActivityService } from "../workspaceAgentActivityService.interface";

type HandoffSharedSyncService = Pick<
  IWorkspaceAgentActivityService,
  | "getHandoffShared"
  | "previewHandoffSharedCommit"
  | "recordHandoffSharedCommit"
>;

export type DesktopHandoffSharedCommitSyncResult =
  | { status: "updated"; snapshot: HandoffSharedSnapshot }
  | { status: "unchanged"; snapshot: HandoffSharedSnapshot }
  | { status: "skipped"; snapshot?: HandoffSharedSnapshot };

export interface DesktopHandoffSharedCommitSyncInput {
  workspaceId: string;
  sourceAgentSessionId: string;
  service: HandoffSharedSyncService;
  /** Read-only preview started while the destination runtime is launching. */
  preview?: Promise<HandoffCommit | undefined>;
  /** Upper bound for the whole read/preview/record flow. Never blocks handoff. */
  timeoutMs?: number;
  /** Test seam only; production uses the workspace BroadcastChannel. */
  broadcast?: (message: null) => void;
}

export const DESKTOP_HANDOFF_SHARED_SYNC_TIMEOUT_MS = 2_500;

/**
 * Refreshes the Handoff group's shared Git snapshot before a destination
 * Session reads it. Any non-Git, unavailable, conflict, timeout, or transport
 * failure is a silent `skipped`: handoff must keep working.
 */
export async function syncDesktopHandoffSharedCommit(
  input: DesktopHandoffSharedCommitSyncInput
): Promise<DesktopHandoffSharedCommitSyncResult> {
  const timeoutMs =
    input.timeoutMs === undefined
      ? DESKTOP_HANDOFF_SHARED_SYNC_TIMEOUT_MS
      : input.timeoutMs;
  const controller = new AbortController();
  let timer: ReturnType<typeof setTimeout> | null = null;
  const channelRef: { current: BroadcastChannel | null } = { current: null };
  const timeout = new Promise<never>((_, reject) => {
    if (!Number.isFinite(timeoutMs) || timeoutMs <= 0) return;
    timer = setTimeout(() => {
      controller.abort();
      reject(new Error("handoff shared commit sync timed out"));
    }, timeoutMs);
  });

  let readSnapshot: HandoffSharedSnapshot | undefined;
  const run = async (): Promise<DesktopHandoffSharedCommitSyncResult> => {
    const { service, sourceAgentSessionId, workspaceId } = input;
    const snapshot: HandoffSharedSnapshot = await service.getHandoffShared(
      workspaceId,
      sourceAgentSessionId,
      controller.signal
    );
    readSnapshot = snapshot;
    const preview = await (input.preview ??
      service.previewHandoffSharedCommit(
        workspaceId,
        sourceAgentSessionId,
        controller.signal
      ));
    if (!preview) return { status: "skipped", snapshot };
    const current = snapshot.commit ?? null;
    const currentCommit = current?.commit ?? null;
    if (
      currentCommit &&
      handoffCommitKey(currentCommit) === handoffCommitKey(preview)
    ) {
      return { snapshot, status: "unchanged" };
    }
    let recorded: HandoffSharedSnapshot;
    try {
      recorded = await service.recordHandoffSharedCommit(
        workspaceId,
        sourceAgentSessionId,
        {
          commit: preview,
          expectedRevision: current?.revision ?? 0,
          ...(current?.note ? { note: current.note } : {})
        },
        controller.signal
      );
    } catch {
      // The write may have lost a race. Re-read once rather than presenting the
      // pre-write snapshot as current; if the re-read also fails, stay unknown.
      try {
        return {
          status: "skipped",
          snapshot: await service.getHandoffShared(
            workspaceId,
            sourceAgentSessionId,
            controller.signal
          )
        };
      } catch {
        return { status: "skipped" };
      }
    }
    if (input.broadcast) {
      input.broadcast(null);
    } else {
      try {
        channelRef.current = new BroadcastChannel(
          `tutti-handoff-shared:${workspaceId}`
        );
        channelRef.current.postMessage(null);
      } catch {
        // Refresh notification is best-effort; the durable record already exists.
      }
    }
    return { snapshot: recorded, status: "updated" };
  };

  try {
    return await Promise.race([run(), timeout]);
  } catch {
    return {
      status: "skipped",
      ...(readSnapshot ? { snapshot: readSnapshot } : {})
    };
  } finally {
    if (timer) clearTimeout(timer);
    channelRef.current?.close();
  }
}

function handoffCommitKey(commit: HandoffCommit): string {
  return [commit.repository, commit.branch, commit.sha, commit.fileChanges]
    .map((value) => value?.trim() ?? "")
    .join("\u0000");
}
