import { useCallback, useEffect, useReducer, useState } from "react";
import type {
  BotClient,
  BotTrigger,
  BotTriggerInput
} from "@tutti-os/client-tuttid-ts";
import { Button, Input } from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import { reduceBotExperienceSearch } from "./botExperienceSearchModel";
import { botErrorMessageKey } from "./botErrorMessage";

export function BotExperienceAndTriggers({
  client,
  botId,
  workspaceId,
  source,
  canGrantFullAccess
}: {
  client: BotClient;
  botId: string;
  workspaceId: string;
  source: string;
  canGrantFullAccess: boolean;
}) {
  const { t } = useTranslation();
  const [{ query, result }, updateSearch] = useReducer(
    reduceBotExperienceSearch,
    { query: "" }
  );
  const notes = result?.items ?? [];
  const unavailable = result?.unavailableSources ?? [];
  const hermesHome = result?.hermesHome;
  const [triggers, setTriggers] = useState<BotTrigger[]>([]);
  const [evidence, setEvidence] = useState("");
  const [rule, setRule] = useState<BotTriggerInput>({
    kind: "interval",
    prompt: "",
    enabled: false,
    everyMinutes: 60
  });
  const [error, setError] = useState<ReturnType<
    typeof botErrorMessageKey
  > | null>(null);
  const [experienceError, setExperienceError] = useState(false);
  const [experienceRevision, setExperienceRevision] = useState(0);
  const [busy, setBusy] = useState(false);

  const loadTriggers = useCallback(async () => {
    const rules = await client.triggers(workspaceId, botId);
    setTriggers(rules.items);
  }, [botId, client, workspaceId]);

  useEffect(() => {
    void loadTriggers().catch((error: unknown) =>
      setError(botErrorMessageKey(error))
    );
  }, [loadTriggers]);

  useEffect(() => {
    const request = new AbortController();
    setExperienceError(false);
    const timer = window.setTimeout(() => {
      void client
        .experience(
          workspaceId,
          botId,
          query,
          source || undefined,
          request.signal
        )
        .then(
          (experience) => {
            if (request.signal.aborted) return;
            updateSearch({ type: "resolved", query, result: experience });
          },
          () => {
            if (!request.signal.aborted) setExperienceError(true);
          }
        );
    }, 300);
    return () => {
      window.clearTimeout(timer);
      request.abort();
    };
  }, [botId, client, experienceRevision, query, source, workspaceId]);

  async function update(
    task: () => Promise<unknown>,
    refresh: () => void | Promise<void> = loadTriggers
  ) {
    setBusy(true);
    setError(null);
    try {
      await task();
      await refresh();
    } catch (error) {
      setError(botErrorMessageKey(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4 border-t pt-3">
      {error || experienceError ? (
        <p role="alert" className="text-sm text-destructive">
          {t(error ?? "bots.error")}
        </p>
      ) : null}
      <details>
        <summary className="cursor-pointer text-sm font-medium">
          {t("bots.experience")}
        </summary>
        <Input
          className="mt-2"
          aria-label={t("bots.searchExperience")}
          placeholder={t("bots.searchExperience")}
          value={query}
          onChange={(event) =>
            updateSearch({ type: "queryChanged", query: event.target.value })
          }
        />
        {hermesHome ? (
          <Input
            className="mt-2"
            readOnly
            aria-label={t("bots.hermesHome")}
            value={hermesHome}
          />
        ) : null}
        {unavailable.map((name) => (
          <p key={name} role="status" className="text-sm">
            {t("bots.sourceUnavailable", { name })}
          </p>
        ))}
        {notes.some(
          (note) =>
            note.state !== "withdrawn" && note.source !== "PersonalAgent"
        ) ? (
          <Input
            className="mt-2"
            value={evidence}
            aria-label={t("bots.evidence")}
            placeholder={t("bots.evidence")}
            onChange={(event) => setEvidence(event.target.value)}
          />
        ) : null}
        <ul className="space-y-2 pt-2">
          {notes.map((note) => (
            <li key={note.id} className="rounded-md border p-2 text-sm">
              <p className="whitespace-pre-wrap">{note.text}</p>
              <p className="text-muted-foreground">
                {
                  {
                    candidate: t("bots.experienceState.candidate"),
                    verified: t("bots.experienceState.verified"),
                    withdrawn: t("bots.experienceState.withdrawn")
                  }[note.state]
                }
                {" · "}
                {note.source}
              </p>
              {note.support.map((item) => (
                <p key={item}>
                  {t("bots.support")}
                  {": "}
                  {item}
                </p>
              ))}
              {note.against.map((item) => (
                <p key={item}>
                  {t("bots.against")}
                  {": "}
                  {item}
                </p>
              ))}
              {note.state !== "withdrawn" && note.source !== "PersonalAgent"
                ? (["support", "against", "withdraw"] as const).map(
                    (action) => (
                      <Button
                        key={action}
                        size="sm"
                        variant="ghost"
                        disabled={
                          busy || (action !== "withdraw" && !evidence.trim())
                        }
                        onClick={() =>
                          void update(
                            () =>
                              client.changeExperience(workspaceId, botId, {
                                id: note.id,
                                action,
                                evidence,
                                sourceSessionId: source || undefined
                              }),
                            () => setExperienceRevision((value) => value + 1)
                          )
                        }
                      >
                        {
                          {
                            support: t("bots.support"),
                            against: t("bots.against"),
                            withdraw: t("bots.withdraw")
                          }[action]
                        }
                      </Button>
                    )
                  )
                : null}
            </li>
          ))}
        </ul>
      </details>
      <details>
        <summary className="cursor-pointer text-sm font-medium">
          {t("bots.triggers")}
        </summary>
        <ul className="space-y-2 py-2">
          {triggers.map(({ nextAt: _nextAt, suspensionReason, ...item }) => (
            <li
              key={item.id}
              className="flex items-center justify-between gap-2 rounded-md border p-2 text-sm"
            >
              <div>
                <p>{item.prompt}</p>
                {suspensionReason ? (
                  <p className="text-muted-foreground" role="status">
                    {suspensionReason === "bot-changed"
                      ? t("bots.triggerSuspended.bot-changed")
                      : t("bots.triggerSuspended.configuration-invalid")}
                  </p>
                ) : null}
              </div>
              <div className="flex flex-wrap justify-end gap-2">
                {item.allowFullAccess ? (
                  <span>{t("bots.fullAccess")}</span>
                ) : null}
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    void update(() =>
                      client.saveTrigger(workspaceId, botId, {
                        ...item,
                        enabled: !item.enabled,
                        allowFullAccess: !item.enabled && item.allowFullAccess
                      })
                    )
                  }
                >
                  {item.enabled ? t("bots.disable") : t("bots.enable")}
                </Button>
                {suspensionReason && canGrantFullAccess ? (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy}
                    onClick={() =>
                      void update(() =>
                        client.saveTrigger(workspaceId, botId, {
                          ...item,
                          enabled: true,
                          allowFullAccess: true
                        })
                      )
                    }
                  >
                    {t("bots.enableWithFullAccess")}
                  </Button>
                ) : null}
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() =>
                    void update(() =>
                      client.deleteTrigger(workspaceId, botId, item.id)
                    )
                  }
                >
                  {t("bots.deleteRule")}
                </Button>
              </div>
            </li>
          ))}
        </ul>
        <form
          className="space-y-2"
          onSubmit={(event) => {
            event.preventDefault();
            void update(async () => {
              await client.saveTrigger(workspaceId, botId, {
                ...rule,
                allowFullAccess: canGrantFullAccess && rule.allowFullAccess,
                sourceSessionId: source || undefined
              });
              setRule({ ...rule, prompt: "", allowFullAccess: false });
            });
          }}
        >
          <label className="block text-sm">
            {t("bots.triggerKind")}
            <select
              className="mt-1 block w-full rounded-md border bg-background px-2 py-1"
              value={rule.kind}
              onChange={(event) =>
                setRule({
                  ...rule,
                  kind: event.target.value as BotTriggerInput["kind"]
                })
              }
            >
              <option value="interval">{t("bots.interval")}</option>
              <option value="turn-completed" disabled={!source}>
                {t("bots.event")}
              </option>
            </select>
          </label>
          {rule.kind === "interval" ? (
            <label className="block text-sm">
              {t("bots.minutes")}
              <Input
                type="number"
                min={1}
                max={43200}
                required
                value={rule.everyMinutes}
                onChange={(event) =>
                  setRule({ ...rule, everyMinutes: Number(event.target.value) })
                }
              />
            </label>
          ) : null}
          <Input
            aria-label={t("bots.prompt")}
            placeholder={t("bots.prompt")}
            value={rule.prompt}
            required
            onChange={(event) =>
              setRule({ ...rule, prompt: event.target.value })
            }
          />
          {canGrantFullAccess ? (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={rule.allowFullAccess ?? false}
                onChange={(event) =>
                  setRule({ ...rule, allowFullAccess: event.target.checked })
                }
              />
              {t("bots.allowFullAccessRule")}
            </label>
          ) : null}
          <Button type="submit" variant="outline" disabled={busy}>
            {t("bots.addDisabledRule")}
          </Button>
        </form>
      </details>
    </div>
  );
}
