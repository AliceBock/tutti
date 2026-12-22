import { useCallback, useEffect, useId, useRef, useState } from "react";
import type { BotClient, BotDefinition } from "@tutti-os/client-tuttid-ts";
import {
  AddLinedIcon,
  Button,
  ChevronDownIcon,
  Dialog,
  MoreHorizontalIcon,
  NavAgentsIcon
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import { WorkspaceBotPanel } from "./WorkspaceBotPanel";
import { useWorkspaceSettingsService } from "./useWorkspaceSettingsService";

export function useWorkspaceBotRailAccessory(
  client: BotClient | undefined,
  workspaceId: string
) {
  "use memo";

  return client
    ? (activeSessionId: string | null) => (
        <WorkspaceBotRail
          key={workspaceId}
          client={client}
          workspaceId={workspaceId}
          activeSessionId={activeSessionId}
        />
      )
    : undefined;
}

function WorkspaceBotRail({
  client,
  workspaceId,
  activeSessionId
}: {
  client: BotClient;
  workspaceId: string;
  activeSessionId: string | null;
}) {
  const { t } = useTranslation();
  const { service: settings } = useWorkspaceSettingsService();
  const [catalog, setCatalog] = useState<BotDefinition[]>();
  const [listError, setListError] = useState(false);
  const [expanded, setExpanded] = useState(true);
  const [entry, setEntry] = useState<BotDefinition | "new" | null>(null);
  const listId = useId();
  const listRequest = useRef(0);
  const channelRef = useRef<BroadcastChannel | null>(null);
  const disclosureRef = useRef<HTMLButtonElement>(null);
  const openerRef = useRef<HTMLButtonElement>(null);

  const refresh = useCallback(() => {
    const requestId = ++listRequest.current;
    setListError(false);
    void client.list().then(
      ({ items }) => {
        if (requestId === listRequest.current) setCatalog(items);
      },
      () => {
        if (requestId === listRequest.current) setListError(true);
      }
    );
  }, [client]);

  useEffect(() => {
    const channel = new BroadcastChannel("tutti:bot-catalog-changed");
    channelRef.current = channel;
    channel.addEventListener("message", refresh);
    window.addEventListener("focus", refresh);
    refresh();

    return () => {
      ++listRequest.current;
      channelRef.current = null;
      channel.close();
      window.removeEventListener("focus", refresh);
    };
  }, [refresh]);

  function updateCatalog(botId: string, saved?: BotDefinition) {
    setCatalog((current) => {
      const items = current ?? [];
      if (!saved) return items.filter(({ id }) => id !== botId);
      return items.some(({ id }) => id === botId)
        ? items.map((item) => (item.id === botId ? saved : item))
        : [...items, saved];
    });
    channelRef.current?.postMessage(null);
    refresh();
  }

  function openPanel(
    opener: HTMLButtonElement,
    initial: BotDefinition | "new"
  ) {
    openerRef.current = opener;
    setEntry(initial);
  }

  return (
    <Dialog
      open={entry !== null}
      onOpenChange={(open) => !open && setEntry(null)}
    >
      <section
        aria-label={t("bots.title")}
        className="nodrag mx-3 mb-3 min-w-0 shrink-0 [-webkit-app-region:no-drag]"
      >
        <div className="flex min-h-[26px] min-w-0 items-center gap-0.5 pr-1">
          <Button
            ref={disclosureRef}
            type="button"
            variant="chrome"
            size="sm"
            aria-expanded={expanded}
            aria-controls={listId}
            className="min-w-0 flex-1 justify-start gap-1.5 px-1 text-[var(--text-secondary)] aria-expanded:bg-transparent hover:aria-expanded:bg-transparency-hover"
            onClick={() => setExpanded((value) => !value)}
          >
            <ChevronDownIcon
              aria-hidden="true"
              className={expanded ? "size-3" : "size-3 -rotate-90"}
            />
            <span className="truncate">{t("bots.title")}</span>
          </Button>
          <Button
            type="button"
            variant="chrome"
            size="icon-xs"
            aria-label={t("bots.new")}
            aria-haspopup="dialog"
            title={t("bots.new")}
            onClick={(event) => openPanel(event.currentTarget, "new")}
          >
            <AddLinedIcon aria-hidden="true" className="size-3.5" />
          </Button>
          <Button
            type="button"
            variant="chrome"
            size="icon-xs"
            aria-label={t("bots.manage")}
            aria-haspopup="dialog"
            title={t("bots.manage")}
            onClick={(event) =>
              openPanel(event.currentTarget, catalog?.[0] ?? "new")
            }
          >
            <MoreHorizontalIcon aria-hidden="true" className="size-3.5" />
          </Button>
        </div>
        <div id={listId} hidden={!expanded}>
          {catalog?.length ? (
            <ul className="max-h-[84px] overflow-y-auto overscroll-y-contain px-0.5">
              {catalog.map((bot) => (
                <li key={bot.id}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-haspopup="dialog"
                    title={bot.name}
                    className="w-full min-w-0 justify-start gap-1.5 px-2"
                    onClick={(event) => openPanel(event.currentTarget, bot)}
                  >
                    <span
                      aria-hidden="true"
                      className="flex size-4 shrink-0 items-center justify-center overflow-hidden text-[var(--text-secondary)]"
                    >
                      {bot.avatar || <NavAgentsIcon className="size-3.5" />}
                    </span>
                    <span className="truncate">{bot.name}</span>
                  </Button>
                </li>
              ))}
            </ul>
          ) : null}
          {listError ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-auto min-h-7 w-full justify-start text-left whitespace-normal text-[var(--text-secondary)]"
              onClick={refresh}
            >
              {t("bots.retryList")}
            </Button>
          ) : !catalog?.length ? (
            <p
              role="status"
              className="px-2.5 py-1 text-xs text-[var(--text-secondary)]"
            >
              {t(catalog ? "bots.empty" : "bots.loading")}
            </p>
          ) : null}
        </div>
      </section>
      {entry !== null ? (
        <WorkspaceBotPanel
          client={client}
          workspaceId={workspaceId}
          activeSessionId={activeSessionId}
          catalog={catalog ?? []}
          initialBot={entry === "new" ? undefined : entry}
          onCatalogChanged={updateCatalog}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            const opener = openerRef.current;
            (opener?.isConnected ? opener : disclosureRef.current)?.focus();
          }}
          onConfigureRuntime={() => {
            setEntry(null);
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
