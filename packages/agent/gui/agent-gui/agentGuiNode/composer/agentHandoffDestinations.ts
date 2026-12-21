import {
  createContext,
  createElement,
  useContext,
  type ReactNode
} from "react";
import type { AgentGUIAgentTarget } from "../../../types";

export interface AgentHandoffDestination {
  agentSessionId: string;
  agentTargetId: string;
  title: string;
  ordinal: number;
  sourceSessionId?: string;
}

export type AgentHandoffTarget = AgentGUIAgentTarget & {
  destinationSessionId?: string;
  createNewHandoffSession?: boolean;
};

export const AgentHandoffDestinationLoader = createContext<
  | ((
      sourceSessionId: string,
      includeSource?: boolean
    ) => Promise<readonly AgentHandoffDestination[]>)
  | null
>(null);
const AgentHandoffSourceSession = createContext<string | null>(null);

export function withAgentHandoffSource(
  source: string | null,
  content: ReactNode
) {
  return createElement(
    AgentHandoffSourceSession.Provider,
    { value: source },
    content
  );
}

export function useAgentHandoffDestinations() {
  const load = useContext(AgentHandoffDestinationLoader);
  const source = useContext(AgentHandoffSourceSession);
  return load && source ? { load, source } : null;
}
