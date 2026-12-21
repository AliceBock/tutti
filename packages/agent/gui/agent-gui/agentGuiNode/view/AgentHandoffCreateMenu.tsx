import { createContext, useContext, useMemo, type ReactNode } from "react";
import type { AgentGUIAgentTarget } from "../../../types";
import type { AgentGUINodeHostActions } from "../AgentGUINode.types";
import { Plus } from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger
} from "@tutti-os/ui-system";
import { filterAgentHandoffTargets } from "../composer/handoffTargetPresentation";
import { translate } from "../../../i18n";
import { AgentHandoffDestinationLoader } from "../composer/agentHandoffDestinations";
import { resolveComposerProviderTargetIconUrl } from "../composer/AgentComposerChrome";
import type { AgentGUIConversationSummary } from "../model/agentGuiConversationTypes";
import { handoffProjectPathForConversation } from "./agentGUIDetailModelHelpers";

type HandoffCreation = {
  targets: readonly AgentGUIAgentTarget[];
  onHandoffConversation: AgentGUINodeHostActions["onHandoffConversation"];
};
const AgentHandoffCreation = createContext<HandoffCreation | null>(null);

export function AgentHandoffCreationProvider({
  targets,
  onHandoffConversation,
  children
}: HandoffCreation & { children: ReactNode }) {
  const load = useContext(AgentHandoffDestinationLoader);
  const creation = useMemo(() => {
    if (!load || !onHandoffConversation) return null;
    const available = filterAgentHandoffTargets(targets, null, true);
    return available.length
      ? { targets: available, onHandoffConversation }
      : null;
  }, [load, targets, onHandoffConversation]);
  return (
    <AgentHandoffCreation.Provider value={creation}>
      {children}
    </AgentHandoffCreation.Provider>
  );
}

// Bind to the card's member, even when another group owns the detail pane.
export function AgentHandoffCreateMenu({
  source,
  isLocked
}: {
  source?: AgentGUIConversationSummary | null;
  isLocked?: () => boolean;
}) {
  const creation = useContext(AgentHandoffCreation);
  if (!creation?.onHandoffConversation || !source) return null;
  const { targets, onHandoffConversation: onHandoff } = creation;
  const label = translate("agentHost.agentGui.handoffCreateConversation");
  return (
    <DropdownMenu key={source.id}>
      <DropdownMenuTrigger
        type="button"
        className="ah-create nodrag"
        aria-label={label}
        title={label}
        disabled={isLocked?.()}
      >
        <Plus size={15} />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        aria-label={label}
        collisionPadding={8}
        className="nodrag w-max min-w-52 max-w-[min(320px,calc(100vw-16px))]"
      >
        {targets.map((target) => (
          <DropdownMenuItem
            key={target.targetId}
            onSelect={() => {
              if (isLocked?.()) return;
              void onHandoff({
                agentTargetId: target.agentTargetId ?? target.targetId,
                provider: target.provider,
                createNewHandoffSession: true,
                sourceAgentSessionId: source.id,
                userProjectPath: handoffProjectPathForConversation(source),
                draftPrompt: ""
              });
            }}
          >
            <img
              width={16}
              height={16}
              src={resolveComposerProviderTargetIconUrl(target)}
              alt=""
            />
            <span className="truncate" title={target.label}>
              {target.label}
            </span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
