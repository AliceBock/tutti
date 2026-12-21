import { useCallback } from "react";
import type { IWorkspaceAgentActivityService } from "../services/workspaceAgentActivityService.interface.ts";

export function useDesktopHandoffDestinationLoader(
  service: IWorkspaceAgentActivityService,
  workspaceId: string
) {
  return useCallback(
    (sourceId: string, includeSource?: boolean) =>
      service.listHandoffDestinations(workspaceId, sourceId, includeSource),
    [service, workspaceId]
  );
}
