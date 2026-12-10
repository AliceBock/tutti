import { useCallback, useRef, useState, type CSSProperties } from "react";
import { MessageCirclePlus } from "lucide-react";
import { Button, PanelIcon } from "@tutti-os/ui-system";
import { ScrollArea } from "@tutti-os/ui-system/components";
import type { AgentSideConversationViewState } from "../../../agentSideConversationViewProjection";
import type { AgentMessageMarkdownWorkspaceAppIcon } from "../../../shared/AgentMessageMarkdown";
import type { WorkspaceLinkAction } from "../../../actions/workspaceLinkActions";
import type { AgentTranscriptVirtualScrollController } from "../../../shared/agentConversation/components/AgentTranscriptView";
import { AgentComposer } from "../AgentComposer";
import type { AgentComposerProps } from "../composer/AgentComposer.types";
import type { AgentGUIProviderSkillOption } from "../model/agentGuiNodeTypes";
import { AgentGUIConversationTimelinePane } from "./AgentGUIConversationTimelinePane";
import { useTranslation } from "../../../i18n/index";
import styles from "../AgentGUINode.styles";

const SIDE_TIMELINE_CONTENT_STYLE: CSSProperties = {
  width: "100%",
  minWidth: "100%",
  minHeight: "100%",
  display: "grid",
  gridTemplateColumns: "minmax(0, 1fr)",
  gap: "24px"
};

export interface AgentGUISideConversationPaneProps {
  active: AgentSideConversationViewState;
  availableSkills: readonly AgentGUIProviderSkillOption[];
  composerProps: AgentComposerProps;
  conversationFlowLabels: {
    thinkingLabel: string;
    toolCallsLabel: (count: number) => string;
    processing: string;
    turnSummary: string;
    userMessageLocator: string;
  };
  isVisible: boolean;
  loadingLabel: string;
  workspaceAppIcons: readonly AgentMessageMarkdownWorkspaceAppIcon[];
  onClose(): void | Promise<void>;
  onFocusChange(focused: boolean): void;
  onRecover?(): Promise<void>;
  onLinkAction?: (action: WorkspaceLinkAction) => void;
}

export type AgentGUISideConversationSurfaceProps = Omit<
  AgentGUISideConversationPaneProps,
  "onClose"
>;

export function AgentGUISideConversationSurface({
  active,
  availableSkills,
  composerProps,
  conversationFlowLabels,
  isVisible,
  loadingLabel,
  workspaceAppIcons,
  onFocusChange,
  onRecover,
  onLinkAction
}: AgentGUISideConversationSurfaceProps): React.JSX.Element {
  const { t } = useTranslation();
  const recoveryAvailable =
    active.error === "side_model_requires_reopen" ||
    active.error === "side_expired" ||
    active.error === "side_send_unconfirmed" ||
    active.error === "side_open_failed";
  const errorLabel =
    active.error === "content_unsupported"
      ? t("agentHost.agentGui.sideContentUnsupported")
      : active.error === "side_model_requires_reopen"
        ? t("agentHost.agentGui.sideModelRequiresReopen")
        : active.error === "side_model_rejected"
          ? t("agentHost.agentGui.sideModelRejected")
          : active.error === "side_model_update_failed"
            ? t("agentHost.agentGui.sideModelUpdateFailed")
            : active.error === "side_turn_failed"
              ? t("agentHost.agentGui.sideTurnFailed")
              : active.error === "side_send_unconfirmed"
                ? t("agentHost.agentGui.sideSendUnconfirmed")
                : active.error === "side_expired"
                  ? t("agentHost.agentGui.sideExpired")
                  : t("agentHost.agentGui.sideOperationFailed");
  const timelineRef = useRef<HTMLDivElement | null>(null);
  const timelineContentRef = useRef<HTMLDivElement | null>(null);
  const virtualScrollControllerRef =
    useRef<AgentTranscriptVirtualScrollController | null>(null);
  const [followEndMode, setFollowEndMode] = useState<"following" | "detached">(
    "following"
  );
  const sideSurfaceRef = useCallback(
    (node: HTMLElement | null) => {
      if (!node || !isVisible) onFocusChange(false);
    },
    [isVisible, onFocusChange]
  );

  return (
    <section
      ref={sideSurfaceRef}
      className={styles.sideSurface}
      aria-label={t("agentHost.agentGui.sidePanelTitle")}
      data-testid="agent-gui-side-panel"
      onFocusCapture={() => onFocusChange(true)}
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          onFocusChange(false);
        }
      }}
    >
      <ScrollArea
        scrollbarMode="native"
        className={styles.sideTimelineFrame}
        viewportRef={timelineRef}
        viewportContentRef={timelineContentRef}
        viewportTestId="agent-gui-side-timeline"
        viewportClassName={styles.sideTimeline}
        viewportContentStyle={SIDE_TIMELINE_CONTENT_STYLE}
        viewportProps={{
          onScroll: (event) => {
            const viewport = event.currentTarget;
            const distance =
              viewport.scrollHeight -
              viewport.clientHeight -
              viewport.scrollTop;
            setFollowEndMode(distance <= 24 ? "following" : "detached");
          }
        }}
      >
        <AgentGUIConversationTimelinePane
          conversation={active.conversation}
          followEndMode={followEndMode}
          isLoading={active.status === "opening"}
          isLoadingOlderMessages={false}
          isVisible={isVisible}
          loadingLabel={loadingLabel}
          empty={
            <div
              className={styles.sideEmptyState}
              data-testid="agent-gui-side-empty-state"
            >
              <MessageCirclePlus
                aria-hidden="true"
                className={styles.sideEmptyStateIcon}
                size={30}
                strokeWidth={1.75}
              />
              <strong className={styles.sideEmptyStateTitle}>
                {t("agentHost.agentGui.sideEmptyTitle")}
              </strong>
              <p className={styles.sideEmptyStateDescription}>
                {t("agentHost.agentGui.sideEmptyDescription")}
              </p>
            </div>
          }
          onLinkAction={onLinkAction}
          availableSkills={availableSkills}
          workspaceAppIcons={workspaceAppIcons}
          labels={conversationFlowLabels}
          virtualScrollControllerRef={virtualScrollControllerRef}
        />
        {active.error ? (
          <div className={styles.sideError} role="status">
            <p>{errorLabel}</p>
            {recoveryAvailable && onRecover ? (
              <Button
                size="sm"
                variant="outline"
                onClick={() => void onRecover().catch(() => {})}
              >
                {active.error === "side_model_requires_reopen"
                  ? t("agentHost.agentGui.sideReopenWithModel")
                  : t("agentHost.agentGui.sideReopen")}
              </Button>
            ) : null}
          </div>
        ) : null}
      </ScrollArea>
      <div className={styles.sideComposer}>
        <AgentComposer {...composerProps} />
      </div>
    </section>
  );
}

export function AgentGUISideConversationPane({
  active,
  availableSkills,
  composerProps,
  conversationFlowLabels,
  isVisible,
  loadingLabel,
  workspaceAppIcons,
  onClose,
  onFocusChange,
  onRecover,
  onLinkAction
}: AgentGUISideConversationPaneProps): React.JSX.Element {
  const { t } = useTranslation();
  const [widthPx, setWidthPx] = useState(440);

  const resize = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    event.preventDefault();
    const handle = event.currentTarget;
    const pane = handle.parentElement;
    const workbench = pane?.parentElement;
    if (!pane || !workbench) return;
    const paneRight = pane.getBoundingClientRect().right;
    const maxWidth = Math.min(
      600,
      Math.max(360, workbench.getBoundingClientRect().width - 320)
    );
    handle.setPointerCapture(event.pointerId);
    const onPointerMove = (moveEvent: PointerEvent) => {
      setWidthPx(
        Math.min(maxWidth, Math.max(360, paneRight - moveEvent.clientX))
      );
    };
    const finish = () => {
      handle.removeEventListener("pointermove", onPointerMove);
      handle.removeEventListener("pointerup", finish);
      handle.removeEventListener("pointercancel", finish);
    };
    handle.addEventListener("pointermove", onPointerMove);
    handle.addEventListener("pointerup", finish);
    handle.addEventListener("pointercancel", finish);
  }, []);

  return (
    <div
      className={styles.sidePane}
      style={{ "--agent-gui-side-pane-width": `${widthPx}px` } as CSSProperties}
    >
      <div
        className={styles.sideResizeHandle}
        role="separator"
        aria-orientation="vertical"
        aria-label={t("agentHost.agentGui.sideResize")}
        tabIndex={0}
        onPointerDown={resize}
        onKeyDown={(event) => {
          if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
          event.preventDefault();
          setWidthPx((current) =>
            Math.min(
              600,
              Math.max(360, current + (event.key === "ArrowLeft" ? 24 : -24))
            )
          );
        }}
      />
      <header className={styles.sideHeader}>
        <button
          type="button"
          className={styles.sideCloseButton}
          aria-label={t("agentHost.agentGui.sideCollapse")}
          title={t("agentHost.agentGui.sideCollapse")}
          onClick={() => {
            void Promise.resolve(onClose()).catch(() => {});
          }}
          disabled={active.status === "closing"}
        >
          <PanelIcon aria-hidden="true" className="size-[18px]" />
        </button>
      </header>
      <AgentGUISideConversationSurface
        active={active}
        availableSkills={availableSkills}
        composerProps={composerProps}
        conversationFlowLabels={conversationFlowLabels}
        isVisible={isVisible}
        loadingLabel={loadingLabel}
        workspaceAppIcons={workspaceAppIcons}
        onFocusChange={onFocusChange}
        onRecover={onRecover}
        onLinkAction={onLinkAction}
      />
    </div>
  );
}
