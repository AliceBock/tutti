import { useEffect, useState } from "react";
import {
  isTuttidProtocolError,
  type HandoffCommit,
  type HandoffSharedSnapshot
} from "@tutti-os/client-tuttid-ts";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Input,
  ShareLinedIcon
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import { HandoffMaterialsEditor } from "./HandoffMaterialsEditor.tsx";
import type { IWorkspaceAgentActivityService } from "../services/workspaceAgentActivityService.interface.ts";
import {
  desktopHandoffSharedContext,
  type DesktopHandoffSharedContext
} from "./desktopHandoffSharedContext.ts";

type SharingService = Pick<
  IWorkspaceAgentActivityService,
  | "bots"
  | "getHandoffShared"
  | "previewHandoffSharedCommit"
  | "recordHandoffSharedCommit"
>;

const handoffSharingErrors = {
  loadingFailed: "workspace.handoffSharing.loadingFailed",
  noCommit: "workspace.handoffSharing.noCommit",
  conflict: "workspace.handoffSharing.conflict",
  saveFailed: "workspace.handoffSharing.saveFailed"
} as const;

export function DesktopHandoffSharedPanel({
  workspaceId,
  agentSessionId,
  service,
  onInsert
}: {
  workspaceId: string;
  agentSessionId: string;
  service: SharingService;
  onInsert: (context: DesktopHandoffSharedContext) => void;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [snapshot, setSnapshot] = useState<HandoffSharedSnapshot>();
  const [draft, setDraft] = useState<{
    commit: HandoffCommit;
    expectedRevision: number;
    note: string;
  }>();
  const [pending, setPending] = useState(false);
  const [errorKey, setErrorKey] = useState<
    "loadingFailed" | "noCommit" | "conflict" | "saveFailed"
  >();
  const [refresh, setRefresh] = useState(0);
  const channelName = `tutti-handoff-shared:${workspaceId}`;

  useEffect(() => {
    if (!open) return;
    const controller = new AbortController();
    const channel = new BroadcastChannel(channelName);
    const invalidate = () => setRefresh((revision) => revision + 1);
    channel.addEventListener("message", invalidate);
    window.addEventListener("focus", invalidate);
    void service
      .getHandoffShared(workspaceId, agentSessionId, controller.signal)
      .then((next) => {
        if (!controller.signal.aborted) {
          setSnapshot((current) =>
            (current?.commit?.revision ?? 0) > (next.commit?.revision ?? 0)
              ? current
              : next
          );
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setSnapshot(undefined);
          setErrorKey("loadingFailed");
        }
      });
    return () => {
      controller.abort();
      channel.close();
      window.removeEventListener("focus", invalidate);
    };
  }, [agentSessionId, channelName, open, refresh, service, workspaceId]);

  const record = snapshot?.commit;

  async function previewCommit() {
    if (!snapshot) return;
    setPending(true);
    setErrorKey(undefined);
    try {
      const commit = await service.previewHandoffSharedCommit(
        workspaceId,
        agentSessionId
      );
      setDraft({
        commit,
        expectedRevision: record?.revision ?? 0,
        note: record?.note ?? ""
      });
    } catch (error) {
      setErrorKey(
        isTuttidProtocolError(error) &&
          error.reason === "handoff_commit_unavailable"
          ? "noCommit"
          : "saveFailed"
      );
    } finally {
      setPending(false);
    }
  }

  async function saveCommit() {
    if (!draft) return;
    setPending(true);
    setErrorKey(undefined);
    try {
      const next = await service.recordHandoffSharedCommit(
        workspaceId,
        agentSessionId,
        draft
      );
      setSnapshot(next);
      setDraft(undefined);
      const channel = new BroadcastChannel(channelName);
      channel.postMessage(null);
      channel.close();
    } catch (error) {
      if (isTuttidProtocolError(error) && error.statusCode === 409) {
        setDraft(undefined);
        setRefresh((revision) => revision + 1);
        setErrorKey("conflict");
      } else {
        setErrorKey("saveFailed");
      }
    } finally {
      setPending(false);
    }
  }

  function insertCommit() {
    const context = desktopHandoffSharedContext(snapshot, t, true);
    if (!context) return;
    onInsert(context);
    setOpen(false);
  }

  const displayedCommit = draft?.commit ?? record?.commit;
  return (
    <>
      <Button
        aria-label={t("workspace.handoffSharing.title")}
        aria-haspopup="dialog"
        title={t("workspace.handoffSharing.title")}
        className="agent-gui-node__composer-menu-trigger nodrag w-auto !gap-1.5"
        data-testid="agent-gui-handoff-sharing-trigger"
        size="sm"
        type="button"
        variant="chrome"
        onClick={() => {
          setSnapshot(undefined);
          setErrorKey(undefined);
          setOpen(true);
        }}
      >
        <ShareLinedIcon
          aria-hidden="true"
          className="size-4"
          data-icon="inline-start"
        />
        <span className="hidden min-[900px]:inline">
          {t("workspace.handoffSharing.title")}
        </span>
      </Button>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          if (pending) return;
          setDraft(undefined);
          setOpen(next);
        }}
      >
        <DialogContent className="max-h-[85vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{t("workspace.handoffSharing.title")}</DialogTitle>
            <DialogDescription>
              {t("workspace.handoffSharing.description")}
            </DialogDescription>
          </DialogHeader>
          <section className="space-y-3">
            <h3 className="text-sm font-medium">
              {t("workspace.handoffSharing.commitTitle")}
            </h3>
            {displayedCommit ? (
              <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
                <dt>{t("workspace.handoffSharing.repository")}</dt>
                <dd className="break-all">{displayedCommit.repository}</dd>
                <dt>{t("workspace.handoffSharing.branch")}</dt>
                <dd className="break-all">{displayedCommit.branch}</dd>
                <dt>{t("workspace.handoffSharing.sha")}</dt>
                <dd className="break-all font-mono">{displayedCommit.sha}</dd>
              </dl>
            ) : snapshot ? (
              <p className="text-sm text-muted-foreground">
                {t("workspace.handoffSharing.empty")}
              </p>
            ) : null}
            {displayedCommit?.fileChanges ? (
              <p className="text-xs text-muted-foreground whitespace-pre-wrap break-all">
                {displayedCommit.fileChanges}
              </p>
            ) : null}
            {draft ? (
              <label className="block space-y-1 text-sm">
                <span>{t("workspace.handoffSharing.note")}</span>
                <Input
                  value={draft.note}
                  maxLength={512}
                  disabled={pending}
                  onChange={(event) =>
                    setDraft({ ...draft, note: event.currentTarget.value })
                  }
                />
              </label>
            ) : record?.note ? (
              <p className="whitespace-pre-wrap break-words text-sm">
                {record.note}
              </p>
            ) : null}
            {errorKey ? (
              <p role="alert" className="text-sm text-destructive">
                {t(handoffSharingErrors[errorKey])}
              </p>
            ) : null}
          </section>
          <div className="flex flex-wrap justify-end gap-2">
            {draft ? (
              <>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={pending}
                  onClick={() => setDraft(undefined)}
                >
                  {t("workspace.handoffSharing.cancel")}
                </Button>
                <Button
                  type="button"
                  disabled={pending}
                  onClick={() => void saveCommit()}
                >
                  {t("workspace.handoffSharing.confirm")}
                </Button>
              </>
            ) : (
              <>
                <Button
                  type="button"
                  variant="outline"
                  disabled={!snapshot || pending}
                  onClick={() => void previewCommit()}
                >
                  {t(
                    record
                      ? "workspace.handoffSharing.update"
                      : "workspace.handoffSharing.record"
                  )}
                </Button>
                <Button
                  type="button"
                  disabled={!record || pending}
                  onClick={insertCommit}
                >
                  {t("workspace.handoffSharing.insert")}
                </Button>
              </>
            )}
          </div>
          {open && service.bots ? (
            <HandoffMaterialsEditor
              key={agentSessionId}
              client={service.bots}
              workspaceId={workspaceId}
              sessionId={agentSessionId}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  );
}
