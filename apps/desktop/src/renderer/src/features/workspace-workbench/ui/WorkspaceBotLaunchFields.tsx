import { useEffect, useEffectEvent, useId, useRef, useState } from "react";
import type {
  BotClient,
  BotSaveInput,
  BotTarget
} from "@tutti-os/client-tuttid-ts";
import {
  Button,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import type { BotLaunchChoices } from "./botLaunchChoices";
import {
  workspaceSettingsSelectContentClass,
  workspaceSettingsSelectTriggerClass
} from "./workspaceSettingsFieldStyles";

const inherit = "__inherit__";
type Choice = { value: string; label: string; requested?: boolean };
type Catalog = Awaited<ReturnType<BotClient["launchOptions"]>>;
type Lookup = { key: string; catalog: Catalog | null };

export function WorkspaceBotLaunchFields({
  client,
  workspaceId,
  target,
  choices,
  onChange,
  onPendingModelChange
}: {
  client: BotClient;
  workspaceId: string;
  target: BotTarget;
  choices: BotLaunchChoices & Pick<BotSaveInput, "permission" | "webSearch">;
  onChange: (patch: BotLaunchChoices & Pick<BotSaveInput, "webSearch">) => void;
  onPendingModelChange: (pending: boolean) => void;
}) {
  const { t } = useTranslation();
  const [lookup, setLookup] = useState<Lookup>();
  const [lastCatalog, setLastCatalog] = useState<Catalog>();
  const [retry, setRetry] = useState(0);
  const [cleared, setCleared] = useState(false);
  const changedModel = useRef<{ value?: string } | undefined>(undefined);
  const targetId = target.id;
  const provider = target.provider;
  const { model, reasoningEffort, speed } = choices;
  const key = JSON.stringify([
    workspaceId,
    targetId,
    provider,
    model || "",
    retry
  ]);

  const reconcileModelChange = useEffectEvent(
    (catalog: Catalog | null, nextModel?: string) => {
      if (!changedModel.current || changedModel.current.value !== nextModel)
        return;
      changedModel.current = undefined;
      const reasoning = catalogReasoning(catalog, nextModel)?.options ?? [];
      const speeds = catalog?.speedConfig?.options ?? [];
      const nextEffort = reasoning.some(
        ({ value }) => value === reasoningEffort
      )
        ? reasoningEffort
        : undefined;
      const nextSpeed = speeds.some(({ value }) => value === speed)
        ? speed
        : undefined;
      setCleared(nextEffort !== reasoningEffort || nextSpeed !== speed);
      onChange({ reasoningEffort: nextEffort, speed: nextSpeed });
      onPendingModelChange(false);
    }
  );

  useEffect(() => {
    const request = new AbortController();
    void client
      .launchOptions(
        workspaceId,
        { id: targetId, provider },
        model,
        request.signal
      )
      .then(
        (catalog) => {
          if (request.signal.aborted) return;
          setLookup({ key, catalog });
          setLastCatalog(catalog);
          reconcileModelChange(catalog, model);
        },
        () => {
          if (request.signal.aborted) return;
          setLookup({ key, catalog: null });
          reconcileModelChange(null, model);
        }
      );
    return () => request.abort();
  }, [client, key, model, provider, targetId, workspaceId]);

  const catalog = lookup?.key === key ? lookup.catalog : undefined;
  const models =
    (catalog ?? lastCatalog)?.modelConfig.options.filter(
      (option) => !option.requested
    ) ?? [];
  const reasoningProfile = catalogReasoning(catalog, model);
  const reasoning = reasoningProfile?.options ?? [];
  const speeds = catalog?.speedConfig?.options ?? [];
  const pending = catalog === undefined;
  const modelPickerEnabled = !!(catalog ?? lastCatalog)?.modelConfig
    .configurable;

  const startup = catalog?.runtimeContext.appServerStartup as
    | { models?: string }
    | undefined;
  const route = catalog?.runtimeContext.modelConfiguration as
    | { source?: string }
    | undefined;
  const supportsSearch =
    target.supportsCachedWebSearch &&
    route?.source === "provider-native" &&
    choices.permission === "full-access";

  function changeModel(next: string | undefined) {
    changedModel.current = { value: next };
    setCleared(false);
    onPendingModelChange(true);
    onChange({ model: next });
  }

  return (
    <fieldset className="grid grid-cols-2 gap-3">
      <legend className="sr-only">{t("bots.launchSettings")}</legend>
      <LaunchSelect
        label={t("bots.model")}
        value={model}
        defaultValue={model ? undefined : catalog?.effectiveSettings.model}
        options={modelPickerEnabled ? models : []}
        loading={pending && !lastCatalog}
        onChange={changeModel}
      />
      <LaunchSelect
        label={t("bots.reasoning")}
        value={reasoningEffort}
        defaultValue={
          reasoningProfile?.defaultValue ??
          catalog?.reasoningConfig.defaultValue
        }
        options={reasoning}
        loading={pending}
        onChange={(value) => onChange({ reasoningEffort: value })}
      />
      {speed || catalog?.speedConfig?.configurable ? (
        <LaunchSelect
          label={t("bots.speed")}
          value={speed}
          defaultValue={catalog?.speedConfig?.defaultValue}
          options={speeds}
          loading={pending}
          onChange={(value) => onChange({ speed: value })}
        />
      ) : null}
      <label className="col-span-2 flex gap-2 text-sm">
        <input
          type="checkbox"
          checked={choices.webSearch ?? false}
          disabled={!supportsSearch && !choices.webSearch}
          onChange={(event) => onChange({ webSearch: event.target.checked })}
        />
        <span>
          {t("bots.webSearch")}
          <span className="block text-muted-foreground">
            {t(
              supportsSearch
                ? "bots.webSearchScope"
                : "bots.webSearchUnavailable"
            )}
          </span>
        </span>
      </label>
      {catalog === null || startup?.models === "loading" ? (
        <div
          role="status"
          className="col-span-2 flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
        >
          {t("bots.launchLoadFailed")}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setRetry((value) => value + 1)}
          >
            {t("bots.launchRetry")}
          </Button>
        </div>
      ) : null}
      {cleared ? (
        <p role="status" className="col-span-2 text-sm text-muted-foreground">
          {t("bots.launchCleared")}
        </p>
      ) : null}
    </fieldset>
  );
}

function catalogReasoning(catalog: Catalog | null | undefined, model?: string) {
  const effectiveModel = model || catalog?.effectiveSettings.model;
  return (
    (effectiveModel
      ? catalog?.reasoningOptionsByModel?.[effectiveModel]
      : undefined) ?? catalog?.reasoningConfig
  );
}

// Adapted from Orca's BotAgentLaunchPicker at 71bed6c5. Keep only explicit
// selections and let the actual Agent determine what the inherited value is.
function LaunchSelect({
  label,
  value,
  defaultValue,
  options,
  loading,
  onChange
}: {
  label: string;
  value?: string;
  defaultValue?: string | null;
  options: readonly Choice[];
  loading: boolean;
  onChange: (value: string | undefined) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const labelId = useId();
  const stale = value && !options.some((option) => option.value === value);
  const defaultLabel =
    options.find((option) => option.value === defaultValue)?.label ??
    defaultValue;
  return (
    <div className="min-w-0 text-sm">
      <label id={labelId} htmlFor={id}>
        {label}
      </label>
      <Select
        value={value || inherit}
        disabled={loading || (!value && options.length === 0)}
        onValueChange={(choice) =>
          onChange(choice === inherit ? undefined : choice)
        }
      >
        <SelectTrigger
          id={id}
          aria-labelledby={labelId}
          className={workspaceSettingsSelectTriggerClass}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent
          position="popper"
          className={workspaceSettingsSelectContentClass}
        >
          <SelectItem value={inherit}>
            {defaultLabel
              ? t("bots.launchInheritedValue", { value: defaultLabel })
              : t("bots.launchInherit")}
          </SelectItem>
          {stale ? (
            <SelectItem value={value} disabled>
              {loading ? value : t("bots.launchUnavailableValue", { value })}
            </SelectItem>
          ) : null}
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {!loading && !value && options.length === 0 ? (
        <p className="text-xs text-muted-foreground">
          {t("bots.launchNoChoices")}
        </p>
      ) : null}
    </div>
  );
}
