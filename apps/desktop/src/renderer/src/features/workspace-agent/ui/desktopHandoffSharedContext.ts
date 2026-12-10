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
  if (!snapshot?.sharedId || !record) return null;
  return {
    type: "quote",
    id: "group-context",
    text: [
      t("workspace.handoffSharing.commitTitle"),
      `${t("workspace.handoffSharing.repository")} ${record.commit.repository}`,
      `${t("workspace.handoffSharing.branch")} ${record.commit.branch}`,
      `${t("workspace.handoffSharing.sha")} ${record.commit.sha}`,
      ...(record.note
        ? [`${t("workspace.handoffSharing.note")} ${record.note}`]
        : [])
    ].join("\n"),
    handoffSharedContext: {
      sharedId: snapshot.sharedId,
      revision: record.revision,
      ...(manual ? { manual: true } : {})
    }
  };
}
