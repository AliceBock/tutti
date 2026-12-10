import { useMemo } from "react";
import { useTranslation } from "../../../i18n";
import { useEngineSelector } from "../../../shared/engine/useEngineSelector";
import { AgentUsageMeter } from "../AgentUsageMeter";
import {
  slashStatusLimitsFromQuotas,
  slashStatusUsageErrorMessage
} from "../AgentGUINode.usage";
import {
  createAgentStatusController,
  subscribeAgentAccountStatus,
  type AgentStatusControllerSnapshot,
  type AgentStatusSource
} from "../controller/AgentStatusController";

const selectSnapshot = (snapshot: AgentStatusControllerSnapshot) => snapshot;

export function AgentTargetUsageTooltipContent({
  agentTargetId,
  label,
  source
}: {
  agentTargetId: string;
  label: string;
  source: AgentStatusSource;
}) {
  const { t } = useTranslation();
  const statusStore = useMemo(() => {
    const controller = createAgentStatusController({ source });
    return {
      getSnapshot: controller.getSnapshot,
      subscribe: (listener: () => void) =>
        subscribeAgentAccountStatus(controller, agentTargetId, listener)
    };
  }, [agentTargetId, source]);
  const { phase, value, errorCode } = useEngineSelector(
    statusStore,
    selectSnapshot
  );

  const limits = slashStatusLimitsFromQuotas(value?.quotas, null, t);
  const usageError = slashStatusUsageErrorMessage(
    value?.limitsErrorCode ?? errorCode,
    t
  );
  return (
    <div
      className="flex min-w-0 flex-col gap-1.5 px-2 py-1.5"
      data-testid="agent-gui-target-usage"
    >
      <span className="font-medium">{label}</span>
      {limits.map((limit) => (
        <AgentUsageMeter
          key={limit.id}
          label={limit.label}
          value={limit.value}
          percent={limit.percentRemaining ?? null}
        />
      ))}
      {phase === "loading" || usageError ? (
        <span className="text-xs text-[var(--text-secondary)]">
          {usageError ?? t("agentHost.agentGui.slashStatusUsageUpdating")}
        </span>
      ) : null}
    </div>
  );
}
