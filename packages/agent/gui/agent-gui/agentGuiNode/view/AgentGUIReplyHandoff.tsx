import { useCallback, useMemo, type ReactNode } from "react";
import { translate } from "../../../i18n";
import type { AgentGUIAgentTarget } from "../../../types";
import type { UiLanguage } from "../../../contexts/settings/domain/agentSettings";
import { AgentReplyActionContext } from "../../../shared/agentConversation/components/agentReplyActionContext";
import { AgentHandoffMenu } from "../composer/AgentHandoffMenu";
import {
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
  labels,
  onHandoff,
  showOwnershipLabels,
  sourceTarget,
  targets
}: {
  children: ReactNode;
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
    (reply: { id: string; text: string }) => (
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
        onSelect={(target) => onHandoff?.(target, { ...reply, type: "quote" })}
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
      {children}
    </AgentReplyActionContext.Provider>
  );
}
