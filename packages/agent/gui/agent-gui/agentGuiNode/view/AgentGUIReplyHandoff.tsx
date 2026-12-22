import { AgentGUIMessageBatchHandoff } from "./AgentGUIMessageBatchHandoff";
import type { AgentGUIBatchHandoff } from "./AgentGUIBatchHandoffMenu";
import { useHandoffNavigation } from "./AgentHandoffNavigation";
import { useAgentGUIRuntime } from "../../../agentActivityRuntime";
import { useEngineSelector } from "../../../shared/engine/useEngineSelector";
import type { AgentConversationVM } from "../../../shared/agentConversation/contracts/agentConversationVM";
import type { AgentGUITextSelectionHandoff } from "./AgentGUITextSelectionActions";
import type { AgentGUIDetailPaneProps } from "./AgentGUIDetailPane.types";
import { useCallback, useContext, useMemo, type ReactNode } from "react";
import { translate } from "../../../i18n";
import type { AgentGUIAgentTarget } from "../../../types";
import type { UiLanguage } from "../../../contexts/settings/domain/agentSettings";
import { AgentReplyActionContext } from "../../../shared/agentConversation/components/agentReplyActionContext";
import { AgentHandoffMenu } from "../composer/AgentHandoffMenu";
import {
  AgentHandoffBatchEnabled,
  useAgentHandoffDestinations,
  type AgentHandoffTarget
} from "../composer/agentHandoffDestinations";
import { filterAgentHandoffTargets } from "../composer/handoffTargetPresentation";
import type {
  AgentComposerQuoteBlock,
  AgentGUINodeViewModel
} from "../model/agentGuiNodeTypes";
import type {
  AgentGUINodeViewProps,
  AgentGUIViewLabels
} from "./AgentGUINodeView.types";
import {
  buildAgentConversationHandoffPrompt,
  describeAgentHandoffSource,
  handoffProjectPathForConversation
} from "./agentGUIDetailModelHelpers";
import { useOptionalStableEventCallback } from "./agentGUIViewUtils";

export function useAgentGUIDetailHandoff({
  labels,
  onHandoffConversation,
  sourceTarget,
  uiLanguage,
  viewModel
}: {
  labels: Pick<AgentGUIViewLabels, "untitledConversationTitle">;
  onHandoffConversation: AgentGUINodeViewProps["onHandoffConversation"];
  sourceTarget: AgentGUIAgentTarget | null;
  uiLanguage: UiLanguage;
  viewModel: Pick<AgentGUINodeViewModel, "rail" | "shell" | "composer">;
}) {
  const { activeConversation, activeConversationId } = viewModel.rail;
  return useOptionalStableEventCallback(
    onHandoffConversation && activeConversationId !== null
      ? (target: AgentHandoffTarget, draftQuote?: AgentComposerQuoteBlock) => {
          const sourceInput = {
            activeConversation,
            labels,
            selectedAgentTarget: sourceTarget,
            uiLanguage,
            workspaceId: viewModel.shell.workspaceId
          };
          const source = draftQuote
            ? describeAgentHandoffSource(sourceInput)
            : null;
          if (
            draftQuote &&
            (!source || source.agentSessionId !== activeConversationId)
          )
            return;
          return onHandoffConversation({
            agentTargetId: target.agentTargetId ?? target.targetId,
            destinationSessionId: target.destinationSessionId,
            createNewHandoffSession: target.createNewHandoffSession,
            draftPrompt: draftQuote
              ? ""
              : buildAgentConversationHandoffPrompt({
                  ...sourceInput,
                  sourceDraftPrompt: viewModel.composer.draftPrompt
                }),
            ...(draftQuote && source
              ? {
                  draftQuote: {
                    ...draftQuote,
                    id: JSON.stringify([
                      source.workspaceId,
                      source.agentSessionId,
                      draftQuote.id
                    ]),
                    source
                  }
                }
              : {}),
            provider: target.provider,
            sourceAgentSessionId: activeConversationId,
            userProjectPath:
              handoffProjectPathForConversation(activeConversation)
          });
        }
      : undefined
  );
}

export function AgentGUIReplyHandoff({
  children,
  batch,
  labels,
  onHandoff,
  showOwnershipLabels,
  sourceTarget,
  targets
}: {
  children: ReactNode;
  batch?: {
    conversation: AgentConversationVM | null;
    source: AgentComposerQuoteBlock["source"] | null;
    onHandoff?: AgentGUIBatchHandoff;
  };
  labels: Pick<
    AgentGUIViewLabels,
    | "handoffConversationMenu"
    | "handoffTargetDeviceSource"
    | "handoffTargetSelf"
    | "handoffTargetShared"
  >;
  onHandoff?: (
    target: AgentHandoffTarget,
    quote: AgentComposerQuoteBlock
  ) => void;
  showOwnershipLabels: boolean;
  sourceTarget: AgentGUIAgentTarget | null;
  targets: readonly AgentGUIAgentTarget[];
}) {
  const chooseDestination = useAgentHandoffDestinations() !== null;
  const menuTargets = useMemo(
    () => filterAgentHandoffTargets(targets, sourceTarget, chooseDestination),
    [sourceTarget, targets, chooseDestination]
  );
  const label = translate("agentHost.agentGui.handoffReply");
  const {
    handoffConversationMenu,
    handoffTargetDeviceSource,
    handoffTargetSelf,
    handoffTargetShared
  } = labels;
  const renderReplyHandoff = useCallback(
    (reply: { id: string; text: string; turnId: string }) => (
      <AgentHandoffMenu
        iconOnly
        isolateTriggerEvents
        labels={{
          action: label,
          deviceSource: handoffTargetDeviceSource,
          menu: handoffConversationMenu,
          self: handoffTargetSelf,
          shared: handoffTargetShared,
          tooltip: label
        }}
        onSelect={(target) =>
          onHandoff?.(target, {
            type: "quote",
            id: reply.id,
            text: reply.text,
            replyReference: {
              turnId: reply.turnId,
              messageId: reply.id
            }
          })
        }
        showOwnershipLabels={showOwnershipLabels}
        targets={menuTargets}
        triggerClassName="size-[22px] min-h-0 p-0"
      />
    ),
    [
      handoffConversationMenu,
      handoffTargetDeviceSource,
      handoffTargetSelf,
      handoffTargetShared,
      label,
      menuTargets,
      onHandoff,
      showOwnershipLabels
    ]
  );
  return (
    <AgentReplyActionContext.Provider
      value={
        onHandoff && (chooseDestination || menuTargets.length > 0)
          ? renderReplyHandoff
          : null
      }
    >
      {batch?.onHandoff ? (
        <AgentGUIMessageBatchHandoff
          conversation={batch.conversation}
          source={batch.source ?? null}
          labels={{
            deviceSource: handoffTargetDeviceSource,
            menu: handoffConversationMenu,
            self: handoffTargetSelf,
            shared: handoffTargetShared
          }}
          onHandoff={batch.onHandoff}
          showOwnershipLabels={showOwnershipLabels}
          targets={targets}
        >
          {children}
        </AgentGUIMessageBatchHandoff>
      ) : (
        children
      )}
    </AgentReplyActionContext.Provider>
  );
}

export function useDetailHandoff({
  actions,
  onLinkAction,
  conversation,
  viewModel,
  homeTargetProjection,
  labels,
  uiLanguage,
  onHandoffConversation,
  showHandoffTargetOwnershipLabels = false
}: Pick<
  AgentGUIDetailPaneProps,
  | "actions"
  | "onLinkAction"
  | "homeTargetProjection"
  | "labels"
  | "uiLanguage"
  | "onHandoffConversation"
  | "showHandoffTargetOwnershipLabels"
> & {
  viewModel: AgentGUINodeViewModel;
  conversation: AgentConversationVM | null;
}) {
  const selectedHomeComposerTarget = homeTargetProjection.selectedAgentTarget;
  const composerProviderTargets =
    viewModel.rail.activeConversationId === null
      ? homeTargetProjection.agentTargets
      : viewModel.rail.agentTargets;
  const composerHandoffProviderTargets = viewModel.composer.handoffAgentTargets;
  const composerProvider =
    viewModel.rail.activeConversationId === null
      ? (selectedHomeComposerTarget?.provider ?? viewModel.shell.data.provider)
      : viewModel.shell.data.provider;
  const composerSelectedProviderTarget =
    viewModel.rail.activeConversationId === null
      ? selectedHomeComposerTarget
      : (viewModel.rail.agentTargets.find((target) => {
          if (target.provider !== viewModel.shell.data.provider) {
            return false;
          }
          const agentTargetId = viewModel.shell.data.agentTargetId;
          return (
            !agentTargetId ||
            target.targetId === agentTargetId ||
            target.agentTargetId === agentTargetId
          );
        }) ?? viewModel.rail.selectedAgentTarget);
  const stableHandoffConversation = useAgentGUIDetailHandoff({
    labels,
    onHandoffConversation,
    sourceTarget: composerSelectedProviderTarget,
    uiLanguage,
    viewModel
  });
  const messageHandoffSource = describeAgentHandoffSource({
    activeConversation: viewModel.rail.activeConversation,
    labels,
    selectedAgentTarget: composerSelectedProviderTarget,
    uiLanguage,
    workspaceId: viewModel.shell.workspaceId
  });
  const batchEnabled = useContext(AgentHandoffBatchEnabled);
  const batchHandoff = useOptionalStableEventCallback<
    Parameters<AgentGUIBatchHandoff>,
    ReturnType<AgentGUIBatchHandoff>
  >(
    batchEnabled && onHandoffConversation
      ? (
          target,
          sourceAgentSessionId,
          draftQuotes,
          handoffBatchRequestId,
          isHandoffSourceCurrent
        ) => {
          const active = viewModel.rail.activeConversation;
          if (
            !active ||
            active.id !== sourceAgentSessionId ||
            sourceAgentSessionId !== viewModel.rail.activeConversationId ||
            !isHandoffSourceCurrent()
          )
            return false;
          return onHandoffConversation({
            agentTargetId: target.agentTargetId ?? target.targetId,
            destinationSessionId: target.destinationSessionId,
            createNewHandoffSession: target.createNewHandoffSession,
            draftPrompt: "",
            draftQuotes,
            handoffBatchRequestId,
            isHandoffSourceCurrent,
            provider: target.provider,
            sourceAgentSessionId,
            userProjectPath: handoffProjectPathForConversation(active)
          });
        }
      : undefined
  );
  const batchMenuLabels = {
    deviceSource: labels.handoffTargetDeviceSource,
    menu: labels.handoffConversationMenu,
    self: labels.handoffTargetSelf,
    shared: labels.handoffTargetShared
  };
  const handoffSelection = useMemo<AgentGUITextSelectionHandoff | null>(() => {
    if (!stableHandoffConversation || !viewModel.rail.activeConversationId)
      return null;
    return {
      labels: {
        action: labels.handoffSelected,
        deviceSource: labels.handoffTargetDeviceSource,
        menu: labels.handoffConversationMenu,
        self: labels.handoffTargetSelf,
        shared: labels.handoffTargetShared,
        tooltip: labels.handoffSelected
      },
      onSelect: (target, text, sourceAgentSessionId) => {
        if (
          !sourceAgentSessionId ||
          sourceAgentSessionId !== viewModel.rail.activeConversationId
        ) {
          return;
        }
        void stableHandoffConversation(target, {
          type: "quote",
          id: crypto.randomUUID(),
          text
        });
      },
      showOwnershipLabels: showHandoffTargetOwnershipLabels,
      sourceTarget: composerSelectedProviderTarget,
      targets: composerHandoffProviderTargets
    };
  }, [
    composerHandoffProviderTargets,
    composerSelectedProviderTarget,
    labels.handoffConversationMenu,
    labels.handoffSelected,
    labels.handoffTargetDeviceSource,
    labels.handoffTargetSelf,
    labels.handoffTargetShared,
    showHandoffTargetOwnershipLabels,
    stableHandoffConversation,
    viewModel.rail.activeConversationId
  ]);

  const { rail, shell, composer } = viewModel;
  const runtime = useAgentGUIRuntime();
  const deletedSessionIds = useEngineSelector(
    runtime.getSessionEngine(shell.workspaceId),
    (state) => state.sessionLifecycle.deletedSessionIds
  );
  const navigation = useHandoffNavigation({
    deletedSessionIds,
    batchHandoff,
    batchMenuLabels,
    showHandoffTargetOwnershipLabels,
    onConfirmDeleteConversation: actions.confirmDeleteConversation,
    deleting:
      viewModel.operations.isDeletingConversation ||
      viewModel.operations.isDeletingProjectConversations,
    workspaceId: shell.workspaceId,
    active: rail.activeConversationId,
    groupId: rail.activeConversation?.handoffGroupId,
    select: actions.selectConversation,
    conversations: rail.conversations,
    targets: composer.handoffAgentTargets,
    conversation,
    fallback: onLinkAction,
    source: rail.activeConversation
  });
  const stableLinkAction = useOptionalStableEventCallback(
    navigation.onLinkAction
  );
  return {
    navigation,
    stableLinkAction,
    composerProviderTargets,
    composerHandoffProviderTargets,
    composerProvider,
    composerSelectedProviderTarget,
    stableHandoffConversation,
    messageBatch: {
      source: messageHandoffSource,
      conversation,
      onHandoff: batchHandoff
    },
    handoffSelection
  };
}
