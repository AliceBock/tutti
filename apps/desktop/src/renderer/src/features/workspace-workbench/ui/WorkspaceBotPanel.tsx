import { useEffect, useState, type FormEvent } from "react";
import type {
  BotCall,
  BotClient,
  BotDefinition,
  BotPermission,
  BotSaveInput,
  BotTarget
} from "@tutti-os/client-tuttid-ts";
import {
  Button,
  DialogContent,
  DialogDescription,
  DialogTitle,
  Input,
  Textarea
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import { BotExperienceAndTriggers } from "./BotExperienceAndTriggers";
import { botErrorMessageKey } from "./botErrorMessage";
import { orcaLaunchChoices } from "./botLaunchChoices";
import { WorkspaceBotLaunchFields } from "./WorkspaceBotLaunchFields";
import {
  botDraftSkillFiles,
  WorkspaceBotSkillsFields
} from "./WorkspaceBotSkillsFields";

const newDefinition: BotSaveInput = {
  name: "",
  agentTargetId: "",
  permission: "read-only",
  allowReferences: true
};

export function WorkspaceBotPanel({
  client,
  workspaceId,
  activeSessionId,
  catalog,
  initialBot,
  onCatalogChanged,
  onCloseAutoFocus,
  onConfigureRuntime
}: {
  client: BotClient;
  catalog: readonly BotDefinition[];
  initialBot?: BotDefinition;
  onCatalogChanged: (botId: string, saved?: BotDefinition) => void;
  onCloseAutoFocus: (event: Event) => void;
  onConfigureRuntime: (provider?: string) => void;
  workspaceId: string;
  activeSessionId?: string | null;
}) {
  const { t } = useTranslation();
  const [targets, setTargets] = useState<
    Awaited<ReturnType<BotClient["targets"]>>
  >([]);
  const [targetsLoaded, setTargetsLoaded] = useState(false);
  const [targetLoadFailed, setTargetLoadFailed] = useState(false);
  const [targetRetry, setTargetRetry] = useState(0);
  const [selected, setSelected] = useState(initialBot);
  const [draft, setDraft] = useState(() => definitionDraft(initialBot));
  const [modelChangePending, setModelChangePending] = useState(false);
  const [importedAgent, setImportedAgent] = useState("");
  const [editing, setEditing] = useState(!initialBot);
  const [prompt, setPrompt] = useState("");
  const [allowFullAccess, setAllowFullAccess] = useState(false);
  const [source, setSource] = useState("");
  const [calls, setCalls] = useState<BotCall[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ReturnType<
    typeof botErrorMessageKey
  > | null>(null);
  const botId = selected?.id;
  const currentTarget = targets.find(({ id }) => id === draft.agentTargetId);
  const permissions = targetPermissions(currentTarget).filter(
    (permission) => !draft.orcaFiles || permission !== "workspace-write"
  );
  const canCallFullAccess =
    selected?.permission === "full-access" &&
    permissions.includes("full-access");
  const needsCallFullAccess =
    canCallFullAccess && !permissions.includes("read-only");
  const permissionLabel = {
    "read-only": t("bots.readOnly"),
    "workspace-write": t("bots.workspaceWrite"),
    "full-access": t("bots.fullAccess")
  };
  const runtimeReason =
    currentTarget?.unavailableReason ??
    (draft.agentTargetId && !currentTarget ? "workspace-agent" : undefined);
  const hasRuntime = targets.some(
    ({ unavailableReason }) => !unavailableReason
  );
  const runtimeReasons = {
    setup: t("bots.runtimeReasons.setup"),
    isolation: t("bots.runtimeReasons.isolation"),
    "native-memory": t("bots.runtimeReasons.native-memory"),
    hermes: t("bots.runtimeReasons.hermes"),
    permission: t("bots.runtimeReasons.permission"),
    "workspace-agent": t("bots.runtimeReasons.workspace-agent")
  };
  const runtimeHelp = {
    setup: t("bots.runtimeHelp.setup"),
    isolation: t("bots.runtimeHelp.isolation"),
    "native-memory": t("bots.runtimeHelp.native-memory"),
    hermes: t("bots.runtimeHelp.hermes"),
    permission: t("bots.runtimeHelp.permission"),
    "workspace-agent": t("bots.runtimeHelp.workspace-agent")
  };
  const choices =
    currentTarget || !draft.agentTargetId
      ? targets
      : [
          ...targets,
          {
            id: draft.agentTargetId,
            name: draft.agentTargetId,
            provider: "",
            workspaceWrite: false,
            permissions: [],
            unavailableReason: "workspace-agent" as const
          }
        ];

  useEffect(() => {
    let disposed = false;
    void client.targets(workspaceId).then(
      (items) => {
        if (!disposed) {
          setTargets(items);
          setTargetsLoaded(true);
          setTargetLoadFailed(false);
        }
      },
      () => {
        if (!disposed) setTargetLoadFailed(true);
      }
    );
    return () => {
      disposed = true;
    };
  }, [client, targetRetry, workspaceId]);

  useEffect(() => {
    if (!botId) return;
    let disposed = false;
    const refresh = () => {
      void client.calls(workspaceId, botId, source || undefined).then(
        ({ items }) => {
          if (!disposed) setCalls(items);
        },
        (error: unknown) => {
          if (!disposed) setError(botErrorMessageKey(error));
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
    setDraft(definitionDraft(bot));
    setModelChangePending(false);
    setImportedAgent("");
    setCalls([]);
    setSource("");
    setAllowFullAccess(false);
    setEditing(!bot);
    setError(null);
  }

  async function action(task: () => Promise<void>) {
    setBusy(true);
    setError(null);
    try {
      await task();
    } catch (error) {
      setError(botErrorMessageKey(error));
    } finally {
      setBusy(false);
    }
  }

  function save(event: FormEvent) {
    event.preventDefault();
    if (busy || modelChangePending) return;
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
        speed,
        permission,
        allowReferences,
        allowSharedMaterials,
        webSearch,
        skillFiles,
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
        workspaceId,
        expectedRevision,
        name,
        avatar,
        role,
        agentTargetId,
        model,
        reasoningEffort,
        speed,
        permission,
        confirmFullAccess: permission === "full-access",
        allowReferences,
        allowSharedMaterials,
        webSearch,
        skillFiles,
        instructions,
        template,
        orcaFiles,
        personalAgentFile,
        personalAgentConfig,
        approvedSkills,
        hermesMemory
      });
      onCatalogChanged(saved.id, saved);
      select(saved);
    });
  }

  function ask(event: FormEvent) {
    event.preventDefault();
    if (!botId || !prompt.trim()) return;
    void action(async () => {
      const accepted = await client.call(workspaceId, botId, {
        id: crypto.randomUUID(),
        prompt: prompt.trim(),
        ...(canCallFullAccess && allowFullAccess
          ? { permission: "full-access" }
          : {})
      });
      setCalls((items) => [...items, accepted]);
      setPrompt("");
      setAllowFullAccess(false);
    });
  }

  return (
    <DialogContent
      className="flex max-h-[85vh] w-[min(94vw,840px)] max-w-none flex-col overflow-hidden sm:max-w-none"
      onCloseAutoFocus={onCloseAutoFocus}
    >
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
              className="min-w-0 justify-start"
              title={bot.name}
              onClick={() => select(bot)}
            >
              {bot.avatar ? <span aria-hidden>{bot.avatar}</span> : null}
              <span className="truncate">{bot.name}</span>
            </Button>
          ))}
        </nav>
        <div className="min-h-0 space-y-4 overflow-y-auto pr-2">
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {t(error)}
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
                      disabled={busy || !targetsLoaded}
                      ref={(node) => {
                        node?.setAttribute("webkitdirectory", "");
                      }}
                      onChange={(event) => {
                        const files = Array.from(event.target.files ?? []);
                        void action(async () => {
                          const orcaFiles = await readOrcaFiles(files);
                          const descriptor = JSON.parse(
                            (orcaFiles["bot.json"] ?? "{}").replace(
                              /^\uFEFF/u,
                              ""
                            )
                          );
                          if (
                            typeof descriptor.name !== "string" ||
                            !descriptor.name.trim()
                          ) {
                            throw new Error("orca_bot_metadata_invalid");
                          }
                          const importedAgent =
                            typeof descriptor.agent === "string"
                              ? descriptor.agent.trim()
                              : "";
                          const importedTargets = targets.filter(
                            ({ importIds }) =>
                              importIds?.includes(importedAgent.toLowerCase())
                          );
                          const importedTarget =
                            importedTargets.length === 1
                              ? importedTargets[0]
                              : undefined;
                          setImportedAgent(importedAgent);
                          setModelChangePending(false);
                          setDraft((current) => ({
                            ...current,
                            orcaFiles,
                            agentTargetId: importedTarget?.id ?? "",
                            permission: defaultPermission(importedTarget),
                            ...orcaLaunchChoices(
                              importedTarget ? descriptor : {}
                            ),
                            approvedSkills: current.approvedSkills?.filter(
                              (id) => id in (current.skillFiles ?? {})
                            ),
                            webSearch: false,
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
                  onChange={(event) => {
                    const agentTargetId = event.target.value;
                    setModelChangePending(false);
                    const target = targets.find(
                      ({ id }) => id === agentTargetId
                    );
                    setDraft({
                      ...draft,
                      agentTargetId,
                      permission: defaultPermission(target),
                      model: undefined,
                      reasoningEffort: undefined,
                      speed: undefined,
                      webSearch: false
                    });
                  }}
                >
                  <option value="" disabled>
                    {t("bots.runtimeChoose")}
                  </option>
                  {choices.map(({ id, name, unavailableReason }) => (
                    <option key={id} value={id} disabled={!!unavailableReason}>
                      {unavailableReason
                        ? t("bots.sourceUnavailable", {
                            name,
                            reason: runtimeReasons[unavailableReason]
                          })
                        : name}
                    </option>
                  ))}
                </select>
              </label>
              {!targetsLoaded ? (
                <div
                  role="status"
                  className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
                >
                  {t(
                    targetLoadFailed
                      ? "bots.targetsLoadFailed"
                      : "bots.targetsLoading"
                  )}
                  {targetLoadFailed ? (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        setTargetLoadFailed(false);
                        setTargetRetry((current) => current + 1);
                      }}
                    >
                      {t("bots.launchRetry")}
                    </Button>
                  ) : null}
                </div>
              ) : null}
              {targetsLoaded &&
              (!hasRuntime ||
                runtimeReason ||
                (draft.orcaFiles && !currentTarget) ||
                currentTarget?.requiresExplicitCredentials) ? (
                <div className="space-y-2">
                  <p role="status" className="text-sm text-muted-foreground">
                    {runtimeReason
                      ? runtimeHelp[runtimeReason]
                      : !hasRuntime
                        ? t("bots.runtimeSetupRequired")
                        : !currentTarget
                          ? t("bots.runtimeImportChoose", {
                              name: importedAgent || t("bots.runtimeUnknown")
                            })
                          : t("bots.runtimeClaude")}
                  </p>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => onConfigureRuntime(currentTarget?.provider)}
                  >
                    {t("bots.openAgentSettings")}
                  </Button>
                </div>
              ) : null}
              {targetsLoaded && runtimeReason ? (
                <p role="status" className="text-sm text-muted-foreground">
                  {runtimeHelp[runtimeReason]}
                </p>
              ) : null}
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
                  value={draft.permission ?? ""}
                  required
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      permission: event.target
                        .value as BotSaveInput["permission"],
                      webSearch:
                        event.target.value === "full-access" && draft.webSearch
                    })
                  }
                >
                  <option value="" disabled>
                    {t("bots.choosePermission")}
                  </option>
                  {permissions.map((permission) => (
                    <option key={permission} value={permission}>
                      {permissionLabel[permission]}
                    </option>
                  ))}
                </select>
                {draft.permission === "full-access" ? (
                  <span className="text-muted-foreground">
                    {t("bots.fullAccessScope")}
                  </span>
                ) : null}
              </label>
              {currentTarget && !currentTarget.unavailableReason ? (
                <WorkspaceBotLaunchFields
                  key={JSON.stringify([
                    workspaceId,
                    currentTarget.id,
                    currentTarget.provider,
                    botId
                  ])}
                  client={client}
                  workspaceId={workspaceId}
                  target={currentTarget}
                  choices={draft}
                  onPendingModelChange={setModelChangePending}
                  onChange={(patch) =>
                    setDraft((current) => ({ ...current, ...patch }))
                  }
                />
              ) : null}
              <WorkspaceBotSkillsFields
                draft={draft}
                bot={selected}
                setDraft={setDraft}
                run={action}
                disabled={busy}
              />
              <fieldset className="space-y-2 rounded-md border p-2">
                <legend>{t("bots.contextTools")}</legend>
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
                    checked={
                      draft.allowSharedMaterials ??
                      draft.allowReferences ??
                      false
                    }
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        allowSharedMaterials: event.target.checked
                      })
                    }
                  />
                  {t("bots.allowSharedMaterials")}
                </label>
                <p className="text-sm text-muted-foreground">
                  {t("bots.externalToolsUnavailable")}
                </p>
              </fieldset>
              <p className="text-sm text-muted-foreground">
                {t("bots.connectionScope")}
              </p>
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
                disabled={
                  busy ||
                  modelChangePending ||
                  !currentTarget ||
                  !!currentTarget.unavailableReason
                }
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
                <span className="text-sm text-muted-foreground">
                  {currentTarget?.name ?? selected.agentTargetId}
                </span>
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
                      onCatalogChanged(selected.id);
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
                      {call.permission ? (
                        <span className="text-muted-foreground">
                          {" "}
                          · {permissionLabel[call.permission]}
                        </span>
                      ) : null}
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
                  {canCallFullAccess ? (
                    <label className="flex items-center gap-2 text-sm">
                      <input
                        type="checkbox"
                        checked={allowFullAccess}
                        onChange={(event) =>
                          setAllowFullAccess(event.target.checked)
                        }
                      />
                      {t("bots.allowFullAccessCall")}
                    </label>
                  ) : null}
                  {!needsCallFullAccess ? (
                    <p className="text-sm text-muted-foreground">
                      {t("bots.callPermission", {
                        permission:
                          permissionLabel[
                            allowFullAccess && canCallFullAccess
                              ? "full-access"
                              : "read-only"
                          ]
                      })}
                    </p>
                  ) : null}
                  <Button
                    type="submit"
                    disabled={
                      busy ||
                      !prompt.trim() ||
                      (needsCallFullAccess && !allowFullAccess) ||
                      !!(targetsLoaded && runtimeReason)
                    }
                  >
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
                canGrantFullAccess={canCallFullAccess}
              />
            </>
          ) : null}
        </div>
      </div>
    </DialogContent>
  );
}

function definitionDraft(bot?: BotDefinition): BotSaveInput {
  return bot
    ? {
        ...bot,
        expectedRevision: bot.revision,
        skillFiles: botDraftSkillFiles(bot),
        allowSharedMaterials: bot.allowSharedMaterials ?? bot.allowReferences
      }
    : { ...newDefinition, allowSharedMaterials: newDefinition.allowReferences };
}

function targetPermissions(target?: BotTarget): BotPermission[] {
  if (!target || target.unavailableReason) return [];
  // A desktop update can connect to an older daemon during restart.
  return (
    target.permissions ??
    (target.workspaceWrite ? ["read-only", "workspace-write"] : ["read-only"])
  );
}

function defaultPermission(target?: BotTarget): BotPermission | undefined {
  return targetPermissions(target).includes("read-only")
    ? "read-only"
    : undefined;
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
