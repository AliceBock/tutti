import type { AgentGUIProps } from "@tutti-os/agent-gui";
import { lazy, Suspense, useCallback } from "react";
import type { DesktopAgentGUIWorkbenchBodyProps } from "./desktopAgentGUIWorkbenchModel.ts";
import type { IWorkspaceAgentActivityService } from "../services/workspaceAgentActivityService.interface.ts";
import { DesktopHandoffSharedPanel } from "./DesktopHandoffSharedPanel.tsx";

type ComposerFooterAccessory = NonNullable<
  AgentGUIProps["renderSlots"]["composerFooterAccessory"]
>;

const AgentSessionReplayComposerFooterAccessory = lazy(() =>
  import("../../agent-session-replay/ui/AgentSessionReplayComposerFooterAccessory.tsx").then(
    (module) => ({ default: module.AgentSessionReplayComposerFooterAccessory })
  )
);

export function useDesktopAgentGUIComposerFooterAccessory(input: {
  agentSessionReplayService: DesktopAgentGUIWorkbenchBodyProps["agentSessionReplayService"];
  nodeId: string;
  runtimeApi: DesktopAgentGUIWorkbenchBodyProps["runtimeApi"];
  sessionRecordingEnabled: boolean;
  sharingService: IWorkspaceAgentActivityService;
  workspaceId: string;
}) {
  const runtimeApi = input.runtimeApi;
  const replayRuntimeActive =
    runtimeApi?.isAgentSessionReplayRuntime?.() === true;
  const replayUiEnabled = replayRuntimeActive || input.sessionRecordingEnabled;
  const renderComposerToolbarAccessory = useCallback<ComposerFooterAccessory>(
    (composer) =>
      composer.handoffGroupId &&
      composer.agentSessionId &&
      composer.appendSharedContext &&
      composer.isActive ? (
        <DesktopHandoffSharedPanel
          key={composer.agentSessionId}
          agentSessionId={composer.agentSessionId}
          workspaceId={input.workspaceId}
          service={input.sharingService}
          onInsert={composer.appendSharedContext}
        />
      ) : null,
    [input.sharingService, input.workspaceId]
  );
  const renderComposerFooterAccessory = useCallback<ComposerFooterAccessory>(
    (composer) =>
      runtimeApi && replayUiEnabled ? (
        <Suspense fallback={null}>
          <AgentSessionReplayComposerFooterAccessory
            composer={composer}
            agentSessionReplayService={input.agentSessionReplayService}
            nodeId={input.nodeId}
            replayRuntimeActive={replayRuntimeActive}
            runtimeApi={runtimeApi}
            sessionRecordingEnabled={input.sessionRecordingEnabled}
            workspaceId={input.workspaceId}
          />
        </Suspense>
      ) : null,
    [
      input.agentSessionReplayService,
      input.nodeId,
      input.sessionRecordingEnabled,
      input.workspaceId,
      replayRuntimeActive,
      replayUiEnabled,
      runtimeApi
    ]
  );
  return { renderComposerFooterAccessory, renderComposerToolbarAccessory };
}
