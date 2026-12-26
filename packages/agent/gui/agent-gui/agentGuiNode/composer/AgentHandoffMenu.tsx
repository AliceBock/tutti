import { useRef, useState, type JSX } from "react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger
} from "@tutti-os/ui-system";
import { Plus } from "lucide-react";
import { cn } from "../../../app/renderer/lib/utils";
import type { AgentGUIAgentTarget } from "../../../types";
import styles from "../AgentGUINode.styles";
import { handoffSessionTitleSuffix } from "../model/agentHandoffSessionTitle";
import {
  AgentComposerHandoffIcon,
  resolveComposerProviderTargetIconUrl
} from "./AgentComposerChrome";
import { resolveHandoffTargetOwnershipLabel } from "./handoffTargetPresentation";
import { AgentGUIOwnerAvatar } from "../AgentGUIOwnerAvatar";
import { translate } from "../../../i18n";
import {
  useAgentHandoffDestinations,
  type AgentHandoffDestination,
  type AgentHandoffTarget
} from "./agentHandoffDestinations";

// Leave enough room for the submenu on at least one side of the root menu.
const handoffMenuMaxWidth = "max-w-[min(420px,calc((100vw-24px)/3))]";

type HandoffMenuTarget = AgentHandoffTarget & { titleSuffix?: string };

export interface AgentHandoffMenuLabels {
  action: string;
  deviceSource?: (deviceLabel: string) => string;
  menu: string;
  self: string;
  shared: string;
  tooltip: string;
}

export interface AgentHandoffMenuProps {
  align?: "center" | "end" | "start";
  contentClassName?: string;
  disabled?: boolean;
  excludedSessionIds?: ReadonlySet<string>;
  iconOnly?: boolean;
  includeSourceDestination?: boolean;
  isolateTriggerEvents?: boolean;
  labels: AgentHandoffMenuLabels;
  onOpenChange?: (open: boolean) => void;
  onSelect: (target: AgentHandoffTarget) => void;
  showOwnershipLabels?: boolean;
  targets: readonly AgentGUIAgentTarget[];
  testId?: string;
  triggerClassName?: string;
  triggerLabel?: string;
}

/** Shared presentation for whole-conversation and single-reply Handoff. */
export function AgentHandoffMenu({
  align = "start",
  contentClassName,
  disabled = false,
  excludedSessionIds,
  iconOnly = false,
  includeSourceDestination,
  isolateTriggerEvents = false,
  labels,
  onOpenChange,
  onSelect,
  showOwnershipLabels = false,
  targets,
  testId,
  triggerClassName,
  triggerLabel = labels.action
}: AgentHandoffMenuProps): JSX.Element {
  const [isIconPlaying, setIsIconPlaying] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const destinationSource = useAgentHandoffDestinations();
  const destinationRequest = useRef(0);
  const [destinationList, setDestinationList] = useState<{
    source: string;
    items: readonly AgentHandoffDestination[] | null;
  }>();
  const menuDisabled = disabled || (!destinationSource && targets.length === 0);
  const tooltip = labels.tooltip.trim();
  const loaded =
    destinationList?.source === destinationSource?.source
      ? destinationList
      : undefined;
  const existing = destinationSource
    ? (loaded?.items ?? [])
        .filter((member) => !excludedSessionIds?.has(member.agentSessionId))
        .map((member) => existingHandoffTarget(member, targets))
    : targets;
  const createLabel = translate("agentHost.agentGui.handoffCreateConversation");
  const createTargets = targets.filter((target) => !target.disabled);

  function loadDestinations(open: boolean) {
    if (!open) {
      setCreateOpen(false);
    }
    onOpenChange?.(open);
    if (!open || !destinationSource) return;
    const { load, source } = destinationSource;
    const request = ++destinationRequest.current;
    setDestinationList(undefined);
    void (includeSourceDestination ? load(source, true) : load(source)).then(
      (items) => {
        if (request === destinationRequest.current)
          setDestinationList({ source, items });
      },
      () => {
        if (request === destinationRequest.current)
          setDestinationList({ source, items: null });
      }
    );
  }

  const stopPropagation = isolateTriggerEvents
    ? (event: { stopPropagation: () => void }) => event.stopPropagation()
    : undefined;
  const trigger = (
    <DropdownMenuTrigger
      type="button"
      disabled={menuDisabled}
      aria-label={labels.action}
      data-testid={testId}
      onBlur={() => setIsIconPlaying(false)}
      onFocus={() => setIsIconPlaying(true)}
      onMouseEnter={() => setIsIconPlaying(true)}
      onMouseLeave={() => setIsIconPlaying(false)}
      className={cn(
        styles.composerMenuTrigger,
        styles.composerProviderSelect,
        styles.composerHandoffTrigger,
        "nodrag inline-flex h-7 items-center justify-center rounded-md px-2 w-auto max-w-[180px]",
        triggerClassName
      )}
    >
      <span className="flex min-w-0 items-center gap-1">
        <AgentComposerHandoffIcon
          disabled={menuDisabled}
          isPlaying={isIconPlaying}
        />
        {!iconOnly ? (
          <span className="min-w-0 truncate">{triggerLabel}</span>
        ) : null}
      </span>
    </DropdownMenuTrigger>
  );

  return (
    <span
      className="contents"
      onClick={stopPropagation}
      onKeyDown={stopPropagation}
      onPointerDown={stopPropagation}
    >
      <DropdownMenu onOpenChange={loadDestinations}>
        {tooltip ? (
          <TooltipProvider delayDuration={120} disableHoverableContent>
            <Tooltip>
              <TooltipTrigger asChild>{trigger}</TooltipTrigger>
              <TooltipContent side="top">{tooltip}</TooltipContent>
            </Tooltip>
          </TooltipProvider>
        ) : (
          trigger
        )}
        <DropdownMenuContent
          align={align}
          side="top"
          collisionPadding={8}
          sticky="always"
          className={cn(
            styles.composerMenuContent,
            styles.composerHandoffMenuContent,
            "nodrag w-max min-w-[min(190px,calc((100vw-24px)/3))]",
            handoffMenuMaxWidth,
            contentClassName
          )}
          aria-label={labels.menu}
        >
          {destinationSource && !loaded?.items ? (
            <DropdownMenuItem disabled>
              {loaded
                ? translate("agentHost.agentGui.handoffDestinationsFailed")
                : translate("agentHost.agentGui.handoffDestinationsLoading")}
            </DropdownMenuItem>
          ) : null}
          {existing.map((target) => (
            <HandoffTargetItem
              key={target.targetId}
              labels={labels}
              showOwnershipLabels={showOwnershipLabels}
              target={target}
              onSelect={onSelect}
            />
          ))}
          {destinationSource && loaded && createTargets.length > 0 ? (
            <>
              {existing.length > 0 ? <DropdownMenuSeparator /> : null}
              <DropdownMenuSub open={createOpen} onOpenChange={setCreateOpen}>
                <DropdownMenuSubTrigger
                  data-testid="agent-gui-handoff-create-trigger"
                  onPointerEnter={(event) => {
                    if (event.pointerType === "mouse") setCreateOpen(true);
                  }}
                >
                  <Plus aria-hidden="true" />
                  {createLabel}
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent
                  aria-label={createLabel}
                  collisionPadding={8}
                  sticky="always"
                  className={cn(
                    "nodrag max-h-(--radix-dropdown-menu-content-available-height) min-w-[min(160px,calc((100vw-24px)/3))] overflow-y-auto",
                    handoffMenuMaxWidth
                  )}
                >
                  {createTargets.map((target) => (
                    <HandoffTargetItem
                      key={target.targetId}
                      labels={labels}
                      showOwnershipLabels={showOwnershipLabels}
                      target={{ ...target, createNewHandoffSession: true }}
                      onSelect={onSelect}
                    />
                  ))}
                </DropdownMenuSubContent>
              </DropdownMenuSub>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
    </span>
  );
}

function existingHandoffTarget(
  member: AgentHandoffDestination,
  targets: readonly AgentGUIAgentTarget[]
): HandoffMenuTarget {
  const target = targets.find(
    (candidate) =>
      (candidate.agentTargetId ?? candidate.targetId) === member.agentTargetId
  );
  const title =
    member.title || translate("agentHost.agentGui.handoffUnnamedSession");
  const titleSuffix = handoffSessionTitleSuffix(member.ordinal);
  const displayTitle = `${title}${titleSuffix}`;
  return {
    ...(target ?? {
      provider: "",
      ref: { kind: "agent-directory", provider: "" }
    }),
    disabled: false,
    agentTargetId: member.agentTargetId,
    targetId: `handoff-session:${member.agentSessionId}`,
    destinationSessionId: member.agentSessionId,
    label: target ? `${target.label} · ${displayTitle}` : displayTitle,
    titleSuffix
  };
}

function HandoffTargetItem({
  labels,
  showOwnershipLabels,
  target,
  onSelect
}: {
  labels: AgentHandoffMenuLabels;
  showOwnershipLabels: boolean;
  target: HandoffMenuTarget;
  onSelect: (target: AgentHandoffTarget) => void;
}) {
  const titleSuffix = target.titleSuffix ?? "";
  const ownershipLabel = showOwnershipLabels
    ? resolveHandoffTargetOwnershipLabel(target, {
        self: labels.self,
        shared: labels.shared
      })
    : null;
  const ownerDeviceLabel = target.ownerDeviceLabel?.trim();
  const deviceSourceLabel = ownerDeviceLabel
    ? (labels.deviceSource?.(ownerDeviceLabel) ?? ownerDeviceLabel)
    : null;
  return (
    <DropdownMenuItem
      aria-label={[target.label, ownershipLabel, deviceSourceLabel]
        .filter(Boolean)
        .join(" ")}
      className={cn(styles.composerMenuItem, "gap-2 py-1.5")}
      disabled={target.disabled}
      // Radix synthesizes a click on release after a press elsewhere. A
      // destination must receive its own click or keyboard activation.
      onPointerUp={(event) => event.preventDefault()}
      onSelect={() => onSelect(target)}
      data-agent-handoff-session-id={target.destinationSessionId}
      data-agent-handoff-create-target={
        target.createNewHandoffSession
          ? (target.agentTargetId ?? target.targetId)
          : undefined
      }
    >
      <span className="relative size-5 shrink-0">
        <img
          alt=""
          aria-hidden="true"
          className="size-5 rounded-[4px]"
          src={resolveComposerProviderTargetIconUrl(target)}
        />
        {target.badge?.iconUrl ? (
          <AgentGUIOwnerAvatar
            className="absolute -bottom-0.5 -right-0.5 size-2.5 rounded-full border border-[var(--background-fronted)] bg-[var(--background-fronted)] text-[7px] leading-none object-cover"
            iconUrl={target.badge.iconUrl}
            label={target.badge.label}
          />
        ) : null}
      </span>
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="flex min-w-0" title={target.label}>
          <span className="truncate">
            {target.label.slice(0, target.label.length - titleSuffix.length)}
          </span>
          {titleSuffix ? (
            <span className="shrink-0 whitespace-pre">{titleSuffix}</span>
          ) : null}
        </span>
        {ownershipLabel || deviceSourceLabel ? (
          <span className="flex min-w-0 items-center gap-1 truncate text-[11px] leading-none text-[var(--agent-gui-text-secondary)]">
            {ownershipLabel ? <span>{ownershipLabel}</span> : null}
            {deviceSourceLabel ? <span>{deviceSourceLabel}</span> : null}
          </span>
        ) : null}
      </span>
    </DropdownMenuItem>
  );
}
