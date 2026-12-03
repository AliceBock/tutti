import type {
  AgentActivityCreateSessionInput,
  AgentActivitySession
} from "@tutti-os/agent-activity-core";
import { isWorkspaceAgentSessionNotFoundError } from "./workspaceAgentActivityDiagnostics.ts";

type HandoffSession = Pick<
  AgentActivitySession,
  "agentSessionId" | "agentTargetId" | "cwd" | "railSectionKey"
>;

export interface DesktopAgentHandoffRequest {
  workspaceId: string;
  sourceAgentSessionId: string;
  agentTargetId: string;
  userProjectPath?: string | null;
}

interface DesktopAgentHandoffDependencies {
  reserve(
    workspaceId: string,
    sourceAgentSessionId: string,
    agentTargetId: string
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
    userProjectPath
  }: DesktopAgentHandoffRequest
): Promise<HandoffSession> {
  const agentSessionId = await dependencies.reserve(
    workspaceId,
    sourceAgentSessionId,
    agentTargetId
  );
  const existing = await dependencies
    .getSession(workspaceId, agentSessionId)
    .catch((error: unknown) => {
      if (!isWorkspaceAgentSessionNotFoundError(error)) throw error;
      return null;
    });
  if (existing) {
    return requireHandoffTarget(existing, agentSessionId, agentTargetId);
  }

  const source = await dependencies.getSession(
    workspaceId,
    sourceAgentSessionId
  );
  const sectionKey = source.railSectionKey?.trim();
  const projectPath = userProjectPath?.trim();
  if (!sectionKey || (sectionKey !== "conversations" && !projectPath)) {
    throw new Error("Handoff source project is unavailable");
  }
  const input: AgentActivityCreateSessionInput = {
    workspaceId,
    agentSessionId,
    agentTargetId,
    clientSubmitId: crypto.randomUUID(),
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
