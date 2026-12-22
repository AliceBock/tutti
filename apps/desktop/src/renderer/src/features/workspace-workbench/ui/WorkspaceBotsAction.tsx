import { useEffect, useState, type FormEvent } from "react";
import type {
  BotCall,
  BotClient,
  BotDefinition,
  BotSaveInput
} from "@tutti-os/client-tuttid-ts";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
  Input,
  Textarea
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import { BotExperienceAndTriggers } from "./BotExperienceAndTriggers";
import { useWorkspaceSettingsService } from "./useWorkspaceSettingsService";

const newDefinition: BotSaveInput = {
  name: "",
  agentTargetId: "local:codex",
  permission: "read-only",
  allowReferences: true
};

export function WorkspaceBotsAction({
  bots,
  workspaceId,
  activeSessionId
}: {
  bots?: BotClient;
  workspaceId: string;
  activeSessionId?: string | null;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const { service: settings } = useWorkspaceSettingsService();
  if (!bots) return null;
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className="text-[var(--workbench-chrome-foreground,var(--foreground))]"
        >
          {t("bots.title")}
        </Button>
      </DialogTrigger>
      {open ? (
        <BotPanel
          key={workspaceId}
          client={bots}
          workspaceId={workspaceId}
          activeSessionId={activeSessionId}
          onConfigureRuntime={() => {
            setOpen(false);
            settings.openPanel(
              { id: workspaceId },
              { pane: "agents", provider: "codex" }
            );
          }}
        />
      ) : null}
    </Dialog>
  );
}

function BotPanel({
  client,
  workspaceId,
  activeSessionId,
  onConfigureRuntime
}: {
  client: BotClient;
  onConfigureRuntime: () => void;
  workspaceId: string;
  activeSessionId?: string | null;
}) {
  const { t } = useTranslation();
  const [targets, setTargets] = useState<
    Awaited<ReturnType<BotClient["targets"]>>
  >([]);
  const [targetsLoaded, setTargetsLoaded] = useState(false);
  const [catalog, setCatalog] = useState<BotDefinition[]>([]);
  const [selected, setSelected] = useState<BotDefinition>();
  const [draft, setDraft] = useState<BotSaveInput>(newDefinition);
  const [editing, setEditing] = useState(true);
  const [prompt, setPrompt] = useState("");
  const [source, setSource] = useState("");
  const [calls, setCalls] = useState<BotCall[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const botId = selected?.id;
  const skills = draft.orcaFiles
    ? Object.entries(draft.orcaFiles)
        .filter(
          ([path, text]) =>
            /^skills\/[^/]+\/SKILL\.md$/u.test(path) && text.trim()
        )
        .map(([id, text]) => ({ id, title: id.split("/")[1], text }))
    : (selected?.importedSkills ?? []);
  const currentTarget = targets.find(({ id }) => id === draft.agentTargetId);
  const choices =
    currentTarget || !draft.agentTargetId
      ? targets
      : [
          ...targets,
          {
            id: draft.agentTargetId,
            name: draft.agentTargetId,
            provider: "",
            selectable: false
          }
        ];

  useEffect(() => {
    let disposed = false;
    void client.targets(workspaceId).then(
      (items) => {
        if (!disposed) {
          setTargets(items);
          setTargetsLoaded(true);
        }
      },
      () => {
        if (!disposed) setError(true);
      }
    );
    void client.list().then(
      ({ items }) => {
        if (!disposed) setCatalog(items);
      },
      () => {
        if (!disposed) setError(true);
      }
    );
    return () => {
      disposed = true;
    };
  }, [client, workspaceId]);

  useEffect(() => {
    if (!botId) return;
    let disposed = false;
    const refresh = () => {
      void client.calls(workspaceId, botId, source || undefined).then(
        ({ items }) => {
          if (!disposed) setCalls(items);
        },
        () => {
          if (!disposed) setError(true);
        }
      );
    };
    refresh();
    const timer = window.setInterval(refresh, 2000);
    return () => {
      disposed = true;
      window.clearInterval(timer);
    };
  }, [botId, client, source, workspaceId]);

  function select(bot?: BotDefinition) {
    setSelected(bot);
    setDraft(bot ? { ...bot, expectedRevision: bot.revision } : newDefinition);
    setCalls([]);
    setSource("");
    setEditing(!bot);
    setError(false);
  }

  async function action(task: () => Promise<void>) {
    setBusy(true);
    setError(false);
    try {
      await task();
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  }

  function save(event: FormEvent) {
    event.preventDefault();
    void action(async () => {
      const {
        id,
        expectedRevision,
        name,
        avatar,
        role,
        agentTargetId,
        model,
        reasoningEffort,
        permission,
        allowReferences,
        instructions,
        template,
        orcaFiles,
        personalAgentFile,
        personalAgentConfig,
        approvedSkills,
        hermesMemory
      } = draft;
      const saved = await client.save({
        id,
        expectedRevision,
        name,
        avatar,
        role,
        agentTargetId,
        model,
        reasoningEffort,
        permission,
        allowReferences,
        instructions,
        template,
        orcaFiles,
        personalAgentFile,
        personalAgentConfig,
        approvedSkills,
        hermesMemory
      });
      setCatalog((items) => [
        ...items.filter((item) => item.id !== saved.id),
        saved
      ]);
      select(saved);
    });
  }

  function ask(event: FormEvent) {
    event.preventDefault();
    if (!botId || !prompt.trim()) return;
    void action(async () => {
      const accepted = await client.call(workspaceId, botId, {
        id: crypto.randomUUID(),
        prompt: prompt.trim()
      });
      setCalls((items) => [...items, accepted]);
      setPrompt("");
    });
  }

  return (
    <DialogContent className="flex max-h-[85vh] w-[min(94vw,840px)] max-w-none flex-col overflow-hidden sm:max-w-none">
      <DialogTitle>{t("bots.title")}</DialogTitle>
      <DialogDescription>{t("bots.hint")}</DialogDescription>
      <div className="grid min-h-0 grid-cols-[minmax(110px,1fr)_minmax(0,3fr)] gap-4">
        <nav
          className="flex flex-col gap-1 overflow-y-auto border-r pr-3"
          aria-label={t("bots.title")}
        >
          <Button variant="outline" disabled={busy} onClick={() => select()}>
            {t("bots.new")}
          </Button>
          {catalog.map((bot) => (
            <Button
              key={bot.id}
              disabled={busy}
              variant={botId === bot.id ? "secondary" : "ghost"}
              className="justify-start truncate"
              onClick={() => select(bot)}
            >
              {bot.avatar ? <span aria-hidden>{bot.avatar}</span> : null}
              {bot.name}
            </Button>
          ))}
        </nav>
        <div className="min-h-0 space-y-4 overflow-y-auto pr-2">
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {t("bots.error")}
            </p>
          ) : null}
          {editing ? (
            <form onSubmit={save} className="space-y-3">
              {!botId ? (
                <>
                  <label className="block text-sm">
                    {t("bots.template")}
                    <select
                      className="mt-1 block w-full rounded-md border bg-background px-2 py-1"
                      value={draft.template ?? ""}
                      disabled={!!draft.orcaFiles}
                      onChange={(event) =>
                        setDraft({
                          ...draft,
                          template:
                            (event.target.value as BotSaveInput["template"]) ||
                            undefined
                        })
                      }
                    >
                      <option value="">{t("bots.blank")}</option>
                      <option value="reviewer">{t("bots.reviewer")}</option>
                      <option value="researcher">{t("bots.researcher")}</option>
                    </select>
                  </label>
                  <label className="block text-sm">
                    {t("bots.orca")}
                    <Input
                      type="file"
                      multiple
                      ref={(node) => {
                        node?.setAttribute("webkitdirectory", "");
                      }}
                      onChange={(event) => {
                        const files = Array.from(event.target.files ?? []);
                        void action(async () => {
                          const orcaFiles = await readOrcaFiles(files);
                          const descriptor = JSON.parse(
                            orcaFiles["bot.json"] ?? "{}"
                          );
                          if (
                            typeof descriptor.name !== "string" ||
                            !descriptor.name.trim()
                          ) {
                            throw new Error("orca_bot_metadata_invalid");
                          }
                          const importedTarget =
                            typeof descriptor.agent === "string"
                              ? descriptor.agent === "claude"
                                ? "local:claude-code"
                                : "local:" + descriptor.agent
                              : "local:codex";
                          setDraft((current) => ({
                            ...current,
                            orcaFiles,
                            agentTargetId: importedTarget,
                            model:
                              typeof descriptor.model === "string"
                                ? descriptor.model
                                : "",
                            approvedSkills: [],
                            template: undefined
                          }));
                        });
                      }}
                    />
                  </label>
                </>
              ) : null}
              <label className="block text-sm">
                {t("bots.name")}
                <Input
                  value={draft.name ?? ""}
                  required={!draft.orcaFiles}
                  onChange={(event) =>
                    setDraft({ ...draft, name: event.target.value })
                  }
                />
              </label>
              <label className="block text-sm">
                {t("bots.avatar")}
                <Input
                  value={draft.avatar ?? ""}
                  maxLength={32}
                  onChange={(event) =>
                    setDraft({ ...draft, avatar: event.target.value })
                  }
                />
              </label>
              <label className="block text-sm">
                {t("bots.role")}
                <Input
                  value={draft.role ?? ""}
                  onChange={(event) =>
                    setDraft({ ...draft, role: event.target.value })
                  }
                />
              </label>
              <label className="block text-sm">
                {t("bots.runtime")}
                <select
                  className="mt-1 block w-full rounded-md border bg-background px-2 py-1"
                  value={draft.agentTargetId}
                  onChange={(event) =>
                    setDraft({ ...draft, agentTargetId: event.target.value })
                  }
                >
                  <option value="" disabled>
                    {t("bots.runtimeChoose")}
                  </option>
                  {choices.map(({ id, name, selectable }) => (
                    <option key={id} value={id} disabled={!selectable}>
                      {selectable
                        ? name
                        : t("bots.sourceUnavailable", { name })}
                    </option>
                  ))}
                </select>
              </label>
              {targetsLoaded &&
              !targets.some(({ selectable }) => selectable) ? (
                <div className="space-y-2">
                  <p role="status" className="text-sm text-muted-foreground">
                    {t("bots.runtimeSetupRequired")}
                  </p>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={onConfigureRuntime}
                  >
                    {t("bots.openAgentSettings")}
                  </Button>
                </div>
              ) : draft.agentTargetId &&
                !currentTarget?.selectable &&
                targetsLoaded ? (
                <p role="status" className="text-sm text-muted-foreground">
                  {t("bots.runtimeRestricted")}
                </p>
              ) : null}
              {skills.length > 0 ? (
                <fieldset className="space-y-2 rounded-md border p-2">
                  <legend>{t("bots.skills")}</legend>
                  <p className="text-sm text-muted-foreground">
                    {t("bots.skillScope")}
                  </p>
                  {skills.map(({ id, title, text }) => (
                    <div key={id}>
                      <label className="flex items-center gap-2 text-sm">
                        <input
                          type="checkbox"
                          checked={draft.approvedSkills?.includes(id) ?? false}
                          onChange={(event) => {
                            const checked = event.target.checked;
                            setDraft((current) => {
                              const approved = current.approvedSkills ?? [];
                              return {
                                ...current,
                                approvedSkills: checked
                                  ? [...approved, id]
                                  : approved.filter((item) => item !== id)
                              };
                            });
                          }}
                        />
                        {title}
                      </label>
                      <details className="text-sm">
                        <summary>{t("bots.skillPreview")}</summary>
                        <pre className="max-h-60 whitespace-pre-wrap overflow-y-auto break-words">
                          {text}
                        </pre>
                      </details>
                    </div>
                  ))}
                </fieldset>
              ) : null}
              <div className="grid grid-cols-2 gap-3">
                <label className="text-sm">
                  {t("bots.model")}
                  <Input
                    value={draft.model ?? ""}
                    onChange={(event) =>
                      setDraft({ ...draft, model: event.target.value })
                    }
                  />
                </label>
                <label className="text-sm">
                  {t("bots.reasoning")}
                  <Input
                    value={draft.reasoningEffort ?? ""}
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        reasoningEffort: event.target.value
                      })
                    }
                  />
                </label>
              </div>
              <label className="block text-sm">
                {t("bots.instructions")}
                <Textarea
                  value={draft.instructions ?? ""}
                  onChange={(event) =>
                    setDraft({ ...draft, instructions: event.target.value })
                  }
                />
              </label>
              <label className="block text-sm">
                {t("bots.permission")}
                <select
                  className="mt-1 block w-full rounded-md border bg-background px-2 py-1"
                  value={draft.permission}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      permission: event.target
                        .value as BotSaveInput["permission"]
                    })
                  }
                >
                  <option value="read-only">{t("bots.readOnly")}</option>
                  <option value="workspace-write">
                    {t("bots.workspaceWrite")}
                  </option>
                </select>
              </label>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={draft.allowReferences ?? false}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      allowReferences: event.target.checked
                    })
                  }
                />
                {t("bots.allowReferences")}
              </label>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={draft.hermesMemory ?? false}
                  onChange={(event) =>
                    setDraft({ ...draft, hermesMemory: event.target.checked })
                  }
                />
                {t("bots.hermes")}
              </label>
              <label className="block text-sm">
                {t("bots.personalAgent")}
                <Input
                  value={draft.personalAgentFile ?? ""}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      personalAgentFile: event.target.value
                    })
                  }
                />
              </label>
              <label className="block text-sm">
                {t("bots.personalAgentConfig")}
                <Input
                  value={draft.personalAgentConfig ?? ""}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      personalAgentConfig: event.target.value
                    })
                  }
                />
              </label>
              <Button
                type="submit"
                disabled={busy || !currentTarget?.selectable}
              >
                {t("bots.save")}
              </Button>
              {selected ? (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => select(selected)}
                >
                  {t("common.cancel")}
                </Button>
              ) : null}
            </form>
          ) : selected ? (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="mr-auto text-base font-medium">
                  {selected.name}
                </h3>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setEditing(true)}
                >
                  {t("bots.edit")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => {
                    if (
                      !window.confirm(
                        t("bots.confirmDelete", { name: selected.name })
                      )
                    )
                      return;
                    void action(async () => {
                      await client.delete(selected.id);
                      setCatalog((items) =>
                        items.filter((item) => item.id !== selected.id)
                      );
                      select();
                    });
                  }}
                >
                  {t("bots.delete")}
                </Button>
              </div>
              <label className="block text-sm">
                {t("bots.source")}
                <Input
                  value={source}
                  onChange={(event) => {
                    setCalls([]);
                    setSource(event.target.value.trim());
                  }}
                />
              </label>
              {activeSessionId && source !== activeSessionId ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setCalls([]);
                    setSource(activeSessionId);
                  }}
                >
                  {t("bots.useCurrentConversation")}
                </Button>
              ) : null}
              <ul className="space-y-3" aria-live="polite">
                {calls.map((call) => (
                  <li key={call.id} className="rounded-md border p-2">
                    <div className="text-sm text-muted-foreground">
                      {call.prompt}
                    </div>
                    <div className="mt-1 whitespace-pre-wrap text-sm">
                      <strong>{call.botName}</strong>
                      {" · "}
                      {
                        {
                          running: t("bots.status.running"),
                          completed: t("bots.status.completed"),
                          failed: t("bots.status.failed"),
                          canceled: t("bots.status.canceled")
                        }[call.status]
                      }
                      {call.continuationStatus ? (
                        <span>
                          {" · "}
                          {
                            {
                              pending: t("bots.continuation.pending"),
                              submitted: t("bots.continuation.submitted"),
                              failed: t("bots.continuation.failed"),
                              interrupted: t("bots.continuation.interrupted")
                            }[call.continuationStatus]
                          }
                        </span>
                      ) : null}
                    </div>
                    {call.result || call.error ? (
                      <p className="mt-1 whitespace-pre-wrap break-words text-sm">
                        {call.result ?? call.error}
                      </p>
                    ) : null}
                    {call.status === "running" ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={busy}
                        onClick={() =>
                          void action(async () => {
                            await client.cancel(
                              workspaceId,
                              selected.id,
                              call.id
                            );
                          })
                        }
                      >
                        {t("common.cancel")}
                      </Button>
                    ) : null}
                  </li>
                ))}
              </ul>
              {!source ? (
                <form onSubmit={ask} className="space-y-2">
                  <Textarea
                    aria-label={t("bots.prompt")}
                    value={prompt}
                    maxLength={16000}
                    onChange={(event) => setPrompt(event.target.value)}
                  />
                  <Button type="submit" disabled={busy || !prompt.trim()}>
                    {t("bots.send")}
                  </Button>
                </form>
              ) : null}
              <BotExperienceAndTriggers
                key={`${selected.id}/${source}`}
                client={client}
                botId={selected.id}
                workspaceId={workspaceId}
                source={source}
              />
            </>
          ) : null}
        </div>
      </div>
    </DialogContent>
  );
}

async function readOrcaFiles(files: File[]): Promise<Record<string, string>> {
  const selected = files
    .map((file) => ({
      file,
      path: file.webkitRelativePath.split("/").slice(1).join("/")
    }))
    .filter(
      ({ path }) =>
        ["bot.json", "SOUL.md", "MEMORY.md"].includes(path) ||
        /^(memory|skills)\/.*\.md$/u.test(path)
    );
  if (
    selected.length > 128 ||
    selected.reduce((total, item) => total + item.file.size, 0) > 512 * 1024
  ) {
    throw new Error("orca_import_too_large");
  }
  return Object.fromEntries(
    await Promise.all(
      selected.map(async ({ file, path }) => [path, await file.text()])
    )
  );
}
