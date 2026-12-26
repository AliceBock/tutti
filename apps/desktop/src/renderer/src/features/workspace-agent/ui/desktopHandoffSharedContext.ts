import type { AgentGUIComposerAppendRequest } from "@tutti-os/agent-gui";
import type { HandoffSharedSnapshot } from "@tutti-os/client-tuttid-ts";
import type { useTranslation } from "@renderer/i18n";

export type DesktopHandoffSharedContext = NonNullable<
  AgentGUIComposerAppendRequest["sharedContext"]
>;

export function desktopHandoffSharedContext(
  snapshot: HandoffSharedSnapshot | undefined,
  t: ReturnType<typeof useTranslation>["t"],
  manual = false
): DesktopHandoffSharedContext | null {
  const record = snapshot?.commit;
  const materialsRevision =
    snapshot?.materialPreview && snapshot.materialsRevision;
  if (!snapshot?.sharedId || (!record && !materialsRevision)) return null;
  const commitPreview = (
    record
      ? [
          t("workspace.handoffSharing.commitTitle"),
          `${t("workspace.handoffSharing.repository")} ${record.commit.repository}`,
          `${t("workspace.handoffSharing.branch")} ${record.commit.branch}`,
          `${t("workspace.handoffSharing.sha")} ${record.commit.sha}`,
          ...(record.commit.fileChanges ? [record.commit.fileChanges] : []),
          ...(record.note
            ? [`${t("workspace.handoffSharing.note")} ${record.note}`]
            : [])
        ]
      : []
  ).join("\n");
  return {
    type: "quote",
    id: "group-context",
    text: [
      ...(commitPreview ? [commitPreview] : []),
      ...(materialsRevision
        ? [t("bots.groupMaterials"), snapshot.materialPreview]
        : [])
    ].join("\n"),
    ...(commitPreview && materialsRevision
      ? { sharedCommitPreview: commitPreview }
      : {}),
    handoffSharedContext: {
      sharedId: snapshot.sharedId,
      revision: record?.revision ?? 0,
      ...(materialsRevision ? { materialsRevision } : {}),
      ...(manual ? { manual: true } : {})
    }
  };
}

import {
  desktopHandoffTargetSharedState,
  type DesktopHandoffTargetSharedState
} from "@shared/agentHandoffSharedState";

export { desktopHandoffTargetSharedState };
export type { DesktopHandoffTargetSharedState };

/**
 * If the target read failed after a successful group sync, the recorded
 * snapshot may advance an existing reference. It is not an automatic
 * delivery: the append path applies it with `existing-only`.
 */
export function desktopHandoffSharedContextFallback(
  sync: {
    status: "updated" | "unchanged" | "skipped";
    snapshot?: HandoffSharedSnapshot;
  },
  t: ReturnType<typeof useTranslation>["t"],
  targetReadFailed: boolean
): DesktopHandoffSharedContext | null {
  if (!targetReadFailed || !sync.snapshot) {
    return null;
  }
  return desktopHandoffSharedContext(sync.snapshot, t);
}
