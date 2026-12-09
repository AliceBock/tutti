import type {
  AgentActivityCreateSessionInput,
  AgentActivitySession
} from "@tutti-os/agent-activity-core";
import { isWorkspaceAgentSessionNotFoundError } from "./workspaceAgentActivityDiagnostics.ts";

type HandoffSession = Pick<
  AgentActivitySession,
  | "agentSessionId"
  | "agentTargetId"
  | "cwd"
  | "handoffGroupId"
  | "railSectionKey"
> & {
  title?: string | null;
};

export interface DesktopAgentHandoffRequest {
  workspaceId: string;
  sourceAgentSessionId: string;
  agentTargetId: string;
  destinationSessionId?: string;
  createRequestId?: string;
  userProjectPath?: string | null;
}

interface DesktopAgentHandoffDependencies {
  reserve(
    workspaceId: string,
    sourceAgentSessionId: string,
    agentTargetId: string,
    choice?: { destinationSessionId?: string; createRequestId?: string }
  ): Promise<string>;
  getSession(
    workspaceId: string,
    agentSessionId: string
  ): Promise<HandoffSession>;
  createSession(
    input: AgentActivityCreateSessionInput
  ): Promise<HandoffSession>;
}

export async function resolveDesktopAgentHandoffSession(
  dependencies: DesktopAgentHandoffDependencies,
  {
    workspaceId,
    sourceAgentSessionId,
    agentTargetId,
    destinationSessionId,
    createRequestId,
    userProjectPath
  }: DesktopAgentHandoffRequest
): Promise<HandoffSession> {
  const [agentSessionId, sourceResult] = await Promise.all([
    destinationSessionId || createRequestId
      ? dependencies.reserve(workspaceId, sourceAgentSessionId, agentTargetId, {
          destinationSessionId,
          createRequestId
        })
      : dependencies.reserve(workspaceId, sourceAgentSessionId, agentTargetId),
    dependencies.getSession(workspaceId, sourceAgentSessionId).then(
      (session) => ({ ok: true as const, session }),
      (error: unknown) => ({ ok: false as const, error })
    )
  ]);
  if (destinationSessionId && agentSessionId !== destinationSessionId) {
    throw new Error("Selected Handoff session is unavailable");
  }
  const existing = await dependencies
    .getSession(workspaceId, agentSessionId)
    .catch((error: unknown) => {
      if (!isWorkspaceAgentSessionNotFoundError(error)) throw error;
      return null;
    });
  if (existing) {
    return requireHandoffTarget(existing, agentSessionId, agentTargetId);
  }
  if (destinationSessionId) {
    throw new Error("Selected Handoff session is unavailable");
  }

  if (!sourceResult.ok) {
    throw sourceResult.error;
  }
  const source = sourceResult.session;
  const sectionKey = source.railSectionKey?.trim();
  const projectPath = userProjectPath?.trim();
  if (!sectionKey || (sectionKey !== "conversations" && !projectPath)) {
    throw new Error("Handoff source project is unavailable");
  }
  const sourceTitle = source.title?.trim();
  const input: AgentActivityCreateSessionInput = {
    workspaceId,
    agentSessionId,
    agentTargetId,
    clientSubmitId: createRequestId ?? crypto.randomUUID(),
    ...(sourceTitle ? { title: sourceTitle } : {}),
    ...(sectionKey === "conversations" || !projectPath
      ? {
          noProject: true,
          railPlacement: {
            version: 1,
            kind: "conversations",
            sectionKey: "conversations"
          }
        }
      : {
          cwd: source.cwd.trim() || projectPath,
          railPlacement: {
            version: 1,
            kind: "project",
            sectionKey,
            projectPath
          }
        })
  };
  return requireHandoffTarget(
    await dependencies.createSession(input),
    agentSessionId,
    agentTargetId
  );
}

function requireHandoffTarget(
  session: HandoffSession,
  sessionId: string,
  targetId: string
): HandoffSession {
  if (
    session.agentSessionId !== sessionId ||
    session.agentTargetId !== targetId
  ) {
    throw new Error("Handoff destination does not match its reservation");
  }
  return session;
}
