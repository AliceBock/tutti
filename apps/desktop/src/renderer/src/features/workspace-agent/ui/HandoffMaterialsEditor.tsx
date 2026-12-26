import { useEffect, useState, type FormEvent } from "react";
import type {
  BotClient,
  BotHandoffMaterialInput,
  BotHandoffMaterials
} from "@tutti-os/client-tuttid-ts";
import { Button, Input, Textarea } from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";

export function HandoffMaterialsEditor({
  client,
  workspaceId,
  sessionId
}: {
  client: BotClient;
  workspaceId: string;
  sessionId: string;
}) {
  const { t } = useTranslation();
  const [snapshot, setSnapshot] = useState<BotHandoffMaterials>();
  const [editingId, setEditingId] = useState<string>();
  const [kind, setKind] = useState<BotHandoffMaterialInput["kind"]>("task");
  const [title, setTitle] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const [reload, setReload] = useState(0);
  const kindLabels = {
    artifact: t("bots.materialArtifact"),
    decision: t("bots.materialDecision"),
    task: t("bots.materialTask")
  };

  useEffect(() => {
    const controller = new AbortController();
    void client
      .handoffMaterials(workspaceId, sessionId, controller.signal)
      .then(
        (current) => {
          if (!controller.signal.aborted) setSnapshot(current);
        },
        () => {
          if (!controller.signal.aborted) setError(true);
        }
      );
    return () => controller.abort();
  }, [client, reload, sessionId, workspaceId]);

  async function save(items: BotHandoffMaterialInput[]) {
    if (!snapshot) return false;
    setError(false);
    setBusy(true);
    try {
      const saved = await client.saveHandoffMaterials(workspaceId, sessionId, {
        revision: snapshot.revision,
        items
      });
      setSnapshot(saved);
      return true;
    } catch {
      setError(true);
      setReload((count) => count + 1);
      return false;
    } finally {
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!snapshot || !title.trim() || !message.trim()) return;
    const item = { id: editingId, kind, title, text: message };
    const entries = inputs(snapshot);
    if (editingId && !entries.some(({ id }) => id === editingId)) {
      setError(true);
      return;
    }
    const next = editingId
      ? entries.map((existing) => (existing.id === editingId ? item : existing))
      : [...entries, item];
    void save(next).then((saved) => {
      if (saved) resetDraft();
    });
  }

  function resetDraft() {
    setEditingId(undefined);
    setKind("task");
    setTitle("");
    setMessage("");
  }

  return (
    <details className="space-y-2 border-t pt-2">
      <summary className="cursor-pointer text-sm font-medium">
        {t("bots.groupMaterials")}
      </summary>
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {t("bots.materialFailed")}
        </p>
      ) : null}
      <p className="text-xs text-muted-foreground">{t("bots.materialScope")}</p>
      <ul className="space-y-2">
        {snapshot?.items.map((item) => (
          <li key={item.id} className="rounded-md border p-2 text-sm">
            <div className="flex items-start justify-between gap-2">
              <span className="font-medium">
                {kindLabels[item.kind]} · {item.title}
              </span>
              <div className="flex flex-wrap justify-end">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => {
                    setEditingId(item.id);
                    setKind(item.kind);
                    setTitle(item.title);
                    setMessage(item.text);
                  }}
                >
                  {t("bots.edit")}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() =>
                    void save(
                      inputs(snapshot).filter((value) => value.id !== item.id)
                    ).then((saved) => {
                      if (saved && editingId === item.id) resetDraft();
                    })
                  }
                >
                  {t("bots.withdraw")}
                </Button>
              </div>
            </div>
            <p className="break-all text-xs text-muted-foreground">
              {t(
                item.agentAuthored ? "bots.materialAgent" : "bots.materialUser"
              )}{" "}
              · {item.sourceSessionId} · v{item.revision}
            </p>
            <p className="whitespace-pre-wrap break-words">{item.text}</p>
          </li>
        ))}
      </ul>
      {snapshot ? (
        <form onSubmit={submit}>
          <fieldset disabled={busy} className="space-y-2">
            <label className="block text-sm">
              {t("bots.materialKind")}
              <select
                className="mt-1 block w-full rounded-md border bg-background px-2 py-1"
                value={kind}
                onChange={(event) =>
                  setKind(event.target.value as BotHandoffMaterialInput["kind"])
                }
              >
                <option value="artifact">{kindLabels.artifact}</option>
                <option value="decision">{kindLabels.decision}</option>
                <option value="task">{kindLabels.task}</option>
              </select>
            </label>
            {kind === "artifact" ? (
              <label className="block text-sm">
                {t("bots.materialFile")}
                <Input
                  type="file"
                  accept=".txt,.md,.csv,.json,.yaml,.yml"
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    if (!file) return;
                    if (file.size > 4000) {
                      setError(true);
                      return;
                    }
                    void file.text().then(
                      (value) => {
                        setTitle(file.name);
                        setMessage(value);
                      },
                      () => setError(true)
                    );
                  }}
                />
              </label>
            ) : null}
            <label className="block text-sm">
              {t("bots.materialTitle")}
              <Input
                required
                maxLength={200}
                value={title}
                onChange={(event) => setTitle(event.target.value)}
              />
            </label>
            <label className="block text-sm">
              {t("bots.materialText")}
              <Textarea
                required
                maxLength={4000}
                value={message}
                onChange={(event) => setMessage(event.target.value)}
              />
            </label>
            <Button
              type="submit"
              disabled={busy || !title.trim() || !message.trim()}
              size="sm"
            >
              {t(
                kind === "decision"
                  ? "bots.materialConfirm"
                  : editingId
                    ? "bots.save"
                    : "bots.materialShare"
              )}
            </Button>
            {editingId ? (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={resetDraft}
              >
                {t("common.cancel")}
              </Button>
            ) : null}
          </fieldset>
        </form>
      ) : null}
    </details>
  );
}

function inputs(snapshot: BotHandoffMaterials): BotHandoffMaterialInput[] {
  return snapshot.items.map(({ id, kind, title, text }) => ({
    id,
    kind,
    title,
    text
  }));
}
