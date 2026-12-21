import {
  ComposerOptionInfoTooltip,
  ComposerModelOptionTooltip
} from "./ComposerOptionTooltips";
import {
  Fragment,
  useContext,
  useState,
  type MouseEvent,
  type PointerEvent
} from "react";
import { OrchestratorContext } from "./composer/useSessionOrchestrator";
import { useOrchestratorEditor } from "./composer/SessionOrchestratorDialog";
import {
  SlidersHorizontal,
  Workflow,
  Brain,
  ChevronDown,
  Star,
  ZapIcon
} from "lucide-react";
import {
  CheckIcon,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
  RefreshIcon,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
  cn
} from "@tutti-os/ui-system";
import type { AgentGUIComposerSettingsVM } from "./model/agentGuiNodeTypes";
import {
  buildComposerModelMenuModel,
  type AgentComposerSettingsMenuLabels,
  type ComposerMenuOption,
  type ComposerMenuSection
} from "./model/composerSettingsMenuModel";
import { useComposerModelChoiceHistory } from "./controller/useComposerModelChoiceHistory";
import { translate } from "../../i18n/index";
import styles from "./AgentGUINode.styles";
import { useModelProviderSwitch } from "./useModelProviderSwitch";
import { ComposerModelLabel } from "./ComposerModelLabel";

export function AgentModelReasoningDropdown({
  composerSettings,
  disabled = false,
  labels,
  modelHistoryTargetId,
  onRetryComposerOptions,
  onSettingsChange
}: {
  composerSettings: AgentGUIComposerSettingsVM;
  disabled?: boolean;
  labels: AgentComposerSettingsMenuLabels;
  /**
   * Optional test/embedding override. Omission uses the controller-projected
   * exact target; explicit null disables model history.
   */
  modelHistoryTargetId?: string | null;
  onRetryComposerOptions?: (options?: {
    force?: boolean;
    section?: "core" | "capabilities" | "connectors";
    waitForFreshModelCatalog?: boolean;
  }) => void;
  onSettingsChange: (patch: {
    model?: string;
    reasoningEffort?: string;
    speed?: string;
  }) => void;
}): React.JSX.Element {
  "use memo";
  const orchestrator = useContext(OrchestratorContext);
  const { configure, dialog } = useOrchestratorEditor(orchestrator);
  const [menuOpen, setMenuOpen] = useState(false);
  const [modelSearchQuery, setModelSearchQuery] = useState("");
  const projectedModelHistory = composerSettings.modelChoiceHistory;
  const modelHistory = useComposerModelChoiceHistory({
    targetId:
      modelHistoryTargetId === undefined
        ? (projectedModelHistory?.targetId ?? null)
        : modelHistoryTargetId,
    catalog: projectedModelHistory?.catalog ?? null
  });
  const {
    enabled: modelHistoryEnabled,
    favoriteModelIds,
    recentModelIds
  } = modelHistory;
  const handleMenuOpenChange = (open: boolean): void => {
    if (open) {
      // Opening the picker is the explicit consumer action that is allowed to
      // wait for an authoritative catalog. Background composer loads keep the
      // last successful list and refresh it asynchronously.
      onRetryComposerOptions?.({ waitForFreshModelCatalog: true });
      // Pick up writes from other windows and clear the previous filter.
      modelHistory.refreshFromStorage();
      setModelSearchQuery("");
    }
    setMenuOpen(open);
  };
  const menu = buildComposerModelMenuModel(composerSettings, labels, {
    favoriteModelIds,
    recentModelIds,
    searchQuery: modelSearchQuery
  });
  const menuDisabled =
    disabled ||
    composerSettings.isSettingsLoading ||
    (!menu.model.show && !menu.speed.show && !orchestrator);
  // While the model list is still loading the trigger shows a placeholder
  // ("Default") that reads like a real selection. Surface a hover hint so the
  // user knows the list is still loading rather than already resolved.
  const isModelLoading =
    composerSettings.isModelOptionsLoading ||
    composerSettings.isSettingsLoading;
  const composerOptionsError = composerSettings.composerOptionsError === true;
  const retryLabel = labels.retry ?? labels.loadingOptions;
  const optionsLoadFailed = labels.optionsLoadFailed ?? retryLabel;
  const retryTooltip = labels.retryTooltip ?? retryLabel;
  const retryDisabled =
    disabled ||
    composerSettings.composerOptionsLoadStatus === "loading" ||
    !onRetryComposerOptions;
  const triggerDisabled = composerOptionsError ? retryDisabled : menuDisabled;
  const applySettingsChange = (patch: {
    model?: string;
    speed?: string;
  }): void => {
    if (patch.model !== undefined && orchestrator?.active)
      orchestrator.select(null);
    onSettingsChange(patch);
    setMenuOpen(false);
  };
  const { applyModelSelection, providerDialog } = useModelProviderSwitch(
    composerSettings,
    triggerDisabled,
    () => setMenuOpen(false),
    (value) => {
      modelHistory.recordRecentModel(value);
      applySettingsChange({ model: value });
    }
  );
  const handleToggleFavoriteModel = (value: string): void => {
    modelHistory.toggleFavoriteModel(value);
  };
  const toggleFavoriteModel = modelHistoryEnabled
    ? handleToggleFavoriteModel
    : undefined;
  const favoriteValueSet = new Set(menu.model.favoriteValues);
  const modelDescriptionPresentation = menu.model.optionDescriptionInline
    ? ("inline" as const)
    : ("model-tooltip" as const);
  const modelListEmpty =
    menu.model.options.length === 0 &&
    menu.model.favoriteOptions.length === 0 &&
    menu.model.recentOptions.length === 0;
  const trigger = (
    <button
      type="button"
      className={cn(
        "w-auto",
        styles.composerMenuTrigger,
        triggerDisabled &&
          "cursor-not-allowed text-[var(--agent-gui-text-tertiary)] opacity-60 hover:text-[var(--agent-gui-text-tertiary)]",
        composerOptionsError &&
          !retryDisabled &&
          "!text-[var(--state-warning)] hover:!text-[var(--state-warning)]",
        !composerOptionsError &&
          (composerSettings.isSettingsLoading ||
            composerSettings.isModelOptionsLoading) &&
          "animate-pulse"
      )}
      aria-label={composerOptionsError ? retryLabel : labels.modelLabel}
      disabled={triggerDisabled}
      onClick={
        composerOptionsError && !retryDisabled
          ? () => onRetryComposerOptions?.()
          : undefined
      }
      data-agent-model-reasoning-trigger="true"
      data-agent-model-source={
        menu.trigger.modelSourceSuffix ? "true" : undefined
      }
      data-agent-composer-options-state={
        composerOptionsError ? "error" : undefined
      }
    >
      <span
        className={cn(
          "flex min-w-0 items-center gap-2 overflow-hidden",
          composerOptionsError ? "flex-none" : "flex-1"
        )}
      >
        {composerOptionsError ? (
          <>
            <RefreshIcon
              aria-hidden
              className={cn(
                "size-3.5 shrink-0",
                retryDisabled
                  ? "text-[var(--agent-gui-text-tertiary)]"
                  : "text-[var(--state-warning)]"
              )}
              data-agent-composer-options-retry-icon="true"
            />
            <span className="shrink-0 whitespace-nowrap">
              {optionsLoadFailed}
            </span>
          </>
        ) : (
          <>
            {menu.speed.show && menu.trigger.isFast ? (
              <ZapIcon
                aria-hidden
                className="size-3.5 shrink-0"
                data-agent-speed-indicator="fast"
                strokeWidth={2.5}
              />
            ) : null}
            <ComposerModelLabel
              label={
                orchestrator?.active
                  ? translate("agentHost.agentGui.sessionOrchestrator.name")
                  : menu.trigger.modelLabel
              }
              sourceSuffix={
                orchestrator?.active
                  ? undefined
                  : menu.trigger.modelSourceSuffix
              }
            />
          </>
        )}
      </span>
      {!composerOptionsError ? (
        <ChevronDown aria-hidden="true" className="shrink-0" size={16} />
      ) : null}
    </button>
  );

  if (composerOptionsError) {
    return (
      <TooltipProvider delayDuration={120}>
        <Tooltip>
          <TooltipTrigger asChild>
            <span
              className="inline-flex"
              tabIndex={retryDisabled ? 0 : undefined}
            >
              {trigger}
            </span>
          </TooltipTrigger>
          <TooltipContent side="top">{retryTooltip}</TooltipContent>
        </Tooltip>
      </TooltipProvider>
    );
  }

  const modelPicker = (
    <DropdownMenu open={menuOpen} onOpenChange={handleMenuOpenChange}>
      {isModelLoading ? (
        // The trigger is disabled while loading, so pointer events never reach
        // it. Target the tooltip at a focusable wrapper span (Radix's pattern
        // for disabled triggers) so hover/focus reliably surfaces the hint.
        <Tooltip>
          <TooltipTrigger asChild>
            <span className="inline-flex" tabIndex={0}>
              <DropdownMenuTrigger asChild disabled={menuDisabled}>
                {trigger}
              </DropdownMenuTrigger>
            </span>
          </TooltipTrigger>
          <TooltipContent side="top">{labels.loadingOptions}</TooltipContent>
        </Tooltip>
      ) : (
        <DropdownMenuTrigger asChild disabled={menuDisabled}>
          {trigger}
        </DropdownMenuTrigger>
      )}
      <DropdownMenuContent
        align="end"
        side="top"
        sideOffset={4}
        collisionPadding={16}
        className={cn(
          styles.composerMenuContent,
          "w-max min-w-[360px] max-w-[calc(100vw-32px)] data-[side=top]:!translate-y-0"
        )}
        data-agent-composer-settings-layout="model-primary"
      >
        {orchestrator && !modelSearchQuery ? (
          <>
            <div className="flex items-center gap-1">
              <DropdownMenuItem
                className="flex-1 gap-2"
                {...composerMenuActivation(() => {
                  setMenuOpen(false);
                  if (orchestrator.active) orchestrator.select(null);
                  else if (!orchestrator.select(orchestrator.preset()))
                    configure();
                })}
              >
                <Workflow size={15} />
                {translate("agentHost.agentGui.sessionOrchestrator.name")}
                {orchestrator.active ? (
                  <CheckIcon className="ml-auto size-4" />
                ) : null}
              </DropdownMenuItem>
              <DropdownMenuItem
                aria-label={translate(
                  "agentHost.agentGui.sessionOrchestrator.configure"
                )}
                {...composerMenuActivation(() => {
                  setMenuOpen(false);
                  configure();
                })}
              >
                <SlidersHorizontal size={15} />
              </DropdownMenuItem>
            </div>
            <DropdownMenuSeparator />
          </>
        ) : null}
        {menu.model.show ? (
          <>
            <DropdownMenuLabel className="flex min-w-0 items-center gap-2">
              <span className="min-w-0 truncate">
                {labels.modelSelectionLabel}
              </span>
              {menu.model.plan ? (
                <span
                  data-agent-model-plan-badge="true"
                  className="min-w-0 shrink truncate rounded-full border border-[var(--line-2)] px-1.5 text-[10px] font-normal leading-4 text-[var(--agent-gui-text-tertiary)]"
                >
                  {translate("agentHost.agentGui.composerModelPlanBadge", {
                    name: menu.model.plan.name
                  })}
                </span>
              ) : null}
            </DropdownMenuLabel>
            {menu.model.searchEnabled ? (
              <div
                className="px-2 pb-1.5"
                // Keep typing local to the input: Radix menu typeahead and
                // arrow-key focus handling must not steal these key events.
                onKeyDown={(event) => event.stopPropagation()}
              >
                <input
                  type="text"
                  value={modelSearchQuery}
                  data-agent-model-search-input="true"
                  placeholder={translate(
                    "agentHost.agentGui.composerModelSearchPlaceholder"
                  )}
                  className="box-border h-7 w-full min-w-0 rounded-[6px] border border-[var(--line-2)] bg-transparent px-2 text-[12px] text-[var(--text-primary)] outline-none placeholder:text-[var(--agent-gui-text-tertiary)] focus:border-[var(--tutti-purple)]"
                  onChange={(event) => setModelSearchQuery(event.target.value)}
                />
              </div>
            ) : null}
            {menu.model.favoriteOptions.length > 0 ? (
              <>
                <DropdownMenuLabel
                  data-agent-model-favorites-group="true"
                  className="text-xs text-[var(--agent-gui-text-tertiary)]"
                >
                  {translate("agentHost.agentGui.composerModelFavoritesGroup")}
                </DropdownMenuLabel>
                <ComposerMenuOptionItems
                  options={menu.model.favoriteOptions}
                  selectedValue={
                    orchestrator?.active ? "" : menu.model.selectedValue
                  }
                  descriptionPresentation={modelDescriptionPresentation}
                  tooltipsEnabled
                  favoriteValues={favoriteValueSet}
                  onToggleFavorite={toggleFavoriteModel}
                  onSelect={applyModelSelection}
                />
              </>
            ) : null}
            {menu.model.recentOptions.length > 0 ? (
              <>
                <DropdownMenuLabel
                  data-agent-model-recents-group="true"
                  className="text-xs text-[var(--agent-gui-text-tertiary)]"
                >
                  {translate("agentHost.agentGui.composerModelRecentsGroup")}
                </DropdownMenuLabel>
                <ComposerMenuOptionItems
                  options={menu.model.recentOptions}
                  selectedValue={
                    orchestrator?.active ? "" : menu.model.selectedValue
                  }
                  descriptionPresentation={modelDescriptionPresentation}
                  tooltipsEnabled
                  favoriteValues={favoriteValueSet}
                  onToggleFavorite={toggleFavoriteModel}
                  onSelect={applyModelSelection}
                />
              </>
            ) : null}
            {(menu.model.favoriteOptions.length > 0 ||
              menu.model.recentOptions.length > 0) &&
            menu.model.options.length > 0 ? (
              <DropdownMenuSeparator />
            ) : null}
            {menu.model.groups.length > 0 ? (
              menu.model.groups.map((group, index) => (
                <Fragment key={group.label ?? `ungrouped-${index}`}>
                  {group.label !== null ? (
                    <DropdownMenuLabel className="text-xs text-[var(--agent-gui-text-tertiary)]">
                      {group.label}
                    </DropdownMenuLabel>
                  ) : null}
                  <ComposerMenuOptionItems
                    options={group.options}
                    selectedValue={
                      orchestrator?.active ? "" : menu.model.selectedValue
                    }
                    descriptionPresentation={modelDescriptionPresentation}
                    tooltipsEnabled
                    favoriteValues={favoriteValueSet}
                    onToggleFavorite={toggleFavoriteModel}
                    onSelect={applyModelSelection}
                  />
                </Fragment>
              ))
            ) : (
              <ComposerMenuOptionItems
                options={menu.model.options}
                selectedValue={
                  orchestrator?.active ? "" : menu.model.selectedValue
                }
                descriptionPresentation={modelDescriptionPresentation}
                tooltipsEnabled
                favoriteValues={favoriteValueSet}
                onToggleFavorite={toggleFavoriteModel}
                onSelect={applyModelSelection}
              />
            )}
            {menu.model.searchEnabled &&
            menu.model.searchQuery &&
            modelListEmpty ? (
              <div
                data-agent-model-search-empty="true"
                className="px-2 py-1.5 text-[12px] text-[var(--agent-gui-text-tertiary)]"
              >
                {translate("agentHost.agentGui.composerModelSearchEmpty")}
              </div>
            ) : null}
          </>
        ) : null}
        {menu.model.show && menu.speed.show ? <DropdownMenuSeparator /> : null}
        {menu.speed.show ? (
          <DropdownMenuSub>
            <DropdownMenuSubTrigger
              className={cn(styles.composerMenuItem, "[&>svg]:!ml-0.5")}
              data-agent-speed-submenu-trigger="true"
            >
              <span className="min-w-0 flex-1 truncate">
                {labels.speedLabel}
              </span>
              <span className="text-[var(--text-tertiary)]">
                {menu.speed.selectedLabel}
              </span>
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent
              className={cn(styles.composerMenuContent, "w-[200px]")}
              data-agent-composer-settings-layout="model-submenu"
            >
              <ComposerMenuOptionItems
                options={menu.speed.options}
                selectedValue={menu.speed.selectedValue}
                descriptionPresentation="inline"
                tooltipsEnabled
                onSelect={(value) => applySettingsChange({ speed: value })}
              />
            </DropdownMenuSubContent>
          </DropdownMenuSub>
        ) : null}
        {menu.switchEffectHint ? (
          <>
            <DropdownMenuSeparator />
            <div
              data-agent-model-switch-hint="true"
              className="px-2 py-1.5 text-[11px] text-[var(--agent-gui-text-tertiary)]"
            >
              {translate("agentHost.agentGui.composerModelSwitchNextTurnHint")}
            </div>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );

  return (
    <>
      {providerDialog}
      {dialog}
      {orchestrator ||
      composerSettings.supportsModel ||
      menu.speed.show ||
      isModelLoading
        ? modelPicker
        : null}
      {menu.reasoning.show && !orchestrator?.active ? (
        <ComposerReasoningDropdown
          disabled={disabled || composerSettings.isSettingsLoading}
          label={labels.reasoningLabel}
          menuLabel={labels.reasoningDegreeLabel}
          reasoning={menu.reasoning}
          onSelect={(reasoningEffort) => onSettingsChange({ reasoningEffort })}
        />
      ) : null}
    </>
  );
}

function ComposerReasoningDropdown({
  disabled,
  label,
  menuLabel,
  reasoning,
  onSelect
}: {
  disabled: boolean;
  label: string;
  menuLabel: string;
  reasoning: ComposerMenuSection;
  onSelect: (value: string) => void;
}): React.JSX.Element {
  const [open, setOpen] = useState(false);
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          className={cn(styles.composerMenuTrigger, "w-auto")}
          aria-label={label}
          title={label}
          disabled={disabled}
          data-agent-reasoning-trigger="true"
        >
          <span className="flex shrink-0 items-center" aria-hidden="true">
            <Brain className="size-3.5" />
          </span>
          <span className="min-w-0 truncate">{reasoning.selectedLabel}</span>
          <ChevronDown aria-hidden="true" className="shrink-0" size={16} />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        side="top"
        sideOffset={4}
        collisionPadding={16}
        className={cn(styles.composerMenuContent, "min-w-[132px]")}
        data-agent-composer-settings-layout="reasoning-primary"
      >
        <DropdownMenuLabel>{menuLabel}</DropdownMenuLabel>
        <DropdownMenuGroup aria-label={label}>
          <ComposerMenuOptionItems
            options={reasoning.options}
            selectedValue={reasoning.selectedValue}
            radioChoices
            descriptionPresentation="tooltip"
            onSelect={(value) => {
              onSelect(value);
              setOpen(false);
            }}
          />
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// Embedded Desktop menus can receive pointerdown without Radix's subsequent
// click. Apply and close on primary press. Keep onSelect for keyboard and AT.
function composerMenuActivation(activate: () => void) {
  return {
    onPointerDown(event: PointerEvent<HTMLDivElement>) {
      if (event.button !== 0 || event.ctrlKey) return;
      if (
        event.target instanceof Element &&
        event.target.closest('[data-agent-model-favorite-toggle="true"]')
      )
        return;
      event.preventDefault();
      activate();
    },
    onClick(event: MouseEvent<HTMLDivElement>) {
      // The item can stay mounted during the exit animation. A pointer click
      // would ask Radix to select it a second time and undo a toggle.
      if (event.detail > 0) event.preventDefault();
    },
    onSelect: activate
  };
}

function ComposerMenuOptionItems({
  options,
  selectedValue,
  descriptionPresentation = "none",
  tooltipsEnabled = true,
  radioChoices = false,
  favoriteValues,
  onToggleFavorite,
  onSelect
}: {
  options: ComposerMenuOption[];
  selectedValue: string;
  descriptionPresentation?: "inline" | "model-tooltip" | "none" | "tooltip";
  tooltipsEnabled?: boolean;
  radioChoices?: boolean;
  /** Values currently favorited; enables the per-option star toggle. */
  favoriteValues?: ReadonlySet<string>;
  onToggleFavorite?: (value: string) => void;
  onSelect: (value: string) => void;
}): React.JSX.Element {
  return (
    <>
      {options.map((option) => {
        const hasDescription = Boolean(option.description);
        const showInlineDescription =
          descriptionPresentation === "inline" && hasDescription;
        const showModelTooltip = descriptionPresentation === "model-tooltip";
        const showTooltipDescription =
          descriptionPresentation === "tooltip" && hasDescription;
        const isFavorite = favoriteValues?.has(option.value) ?? false;
        const favoriteToggle = onToggleFavorite ? (
          <button
            type="button"
            data-agent-model-favorite-toggle="true"
            data-favorited={isFavorite ? "true" : "false"}
            aria-label={translate(
              isFavorite
                ? "agentHost.agentGui.composerModelFavoriteRemove"
                : "agentHost.agentGui.composerModelFavoriteAdd"
            )}
            className={cn(
              "ml-1 inline-flex size-5 shrink-0 items-center justify-center rounded-[4px] text-[var(--agent-gui-text-tertiary)] transition-opacity hover:text-[var(--text-secondary)]",
              isFavorite
                ? "text-[var(--tutti-purple)] opacity-100 hover:text-[var(--tutti-purple)]"
                : "opacity-0 group-hover/composer-option:opacity-100 group-data-[highlighted]/composer-option:opacity-100"
            )}
            // Pointer activation is applied on pointerup because embedded
            // Radix menu controls do not reliably receive a compatibility
            // click. The parent row ignores this control below.
            onPointerUp={(event) => {
              const shouldToggle = event.button === 0 && !event.ctrlKey;
              if (shouldToggle) {
                event.stopPropagation();
                onToggleFavorite(option.value);
              }
            }}
            onClick={(event) => {
              event.preventDefault();
              event.stopPropagation();
              const isKeyboardActivation = event.detail === 0;
              if (isKeyboardActivation) {
                onToggleFavorite(option.value);
              }
            }}
          >
            <Star
              aria-hidden
              className="size-3.5"
              fill={isFavorite ? "currentColor" : "none"}
              strokeWidth={2}
            />
          </button>
        ) : null;
        const item = (
          <DropdownMenuItem
            key={option.value}
            {...(radioChoices
              ? {
                  role: "menuitemradio",
                  "aria-checked": option.value === selectedValue
                }
              : {})}
            className={cn(
              styles.composerMenuItem,
              "group/composer-option",
              showModelTooltip &&
                "min-h-[40px] max-w-full items-center px-3 py-2",
              showInlineDescription && "items-start"
            )}
            data-agent-model-option={showModelTooltip ? "true" : undefined}
            data-testid="agent-gui-model-option"
            data-agent-model-selected={
              option.value === selectedValue ? "true" : "false"
            }
            data-agent-model-value={option.value}
            {...composerMenuActivation(() => onSelect(option.value))}
          >
            {showModelTooltip ? (
              <span className="flex min-w-0 flex-1 items-baseline gap-2 overflow-hidden">
                <ComposerModelLabel
                  label={option.label}
                  sourceSuffix={option.modelSourceSuffix}
                  className="leading-[1.15]"
                />
                {option.summary && option.summary.length > 0 ? (
                  <span className="flex min-w-0 shrink-0 items-baseline gap-1.5 overflow-hidden text-[var(--agent-gui-text-tertiary)]">
                    {option.summary.map((summary) => (
                      <span
                        key={summary}
                        className="max-w-[64px] truncate leading-[1.15]"
                      >
                        {summary}
                      </span>
                    ))}
                  </span>
                ) : null}
              </span>
            ) : (
              <span
                className={cn(
                  "flex min-w-0 flex-1 flex-col",
                  showInlineDescription ? "gap-0.5" : "gap-0"
                )}
              >
                <span className="flex min-w-0 items-center gap-1.5">
                  <ComposerModelLabel
                    label={option.label}
                    sourceSuffix={option.modelSourceSuffix}
                    className="leading-[1.15]"
                  />
                  {showTooltipDescription && option.description ? (
                    <ComposerOptionInfoTooltip
                      description={option.description}
                      tooltipsEnabled={tooltipsEnabled}
                    />
                  ) : null}
                </span>
                {showInlineDescription && option.description ? (
                  <span className="whitespace-normal text-[11px] leading-[1.2] text-[var(--text-tertiary)]">
                    {option.description}
                  </span>
                ) : null}
              </span>
            )}
            {favoriteToggle}
            <CheckIcon
              aria-hidden
              className={cn(
                "ml-2 size-3.5 shrink-0 text-[var(--tutti-purple)]",
                option.value !== selectedValue && "invisible"
              )}
            />
          </DropdownMenuItem>
        );
        return showModelTooltip ? (
          <ComposerModelOptionTooltip
            key={option.value}
            option={option}
            tooltipsEnabled={tooltipsEnabled}
          >
            {item}
          </ComposerModelOptionTooltip>
        ) : (
          item
        );
      })}
    </>
  );
}
