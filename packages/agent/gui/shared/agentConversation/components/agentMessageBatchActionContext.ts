import { createContext, type ReactNode } from "react";
import type {
  AgentMessageContentVM,
  AgentMessageRowVM
} from "../contracts/agentMessageRowVM";

export const AgentMessageBatchActionContext = createContext<{
  selecting: boolean;
  render: (row: AgentMessageRowVM, part: AgentMessageContentVM) => ReactNode;
} | null>(null);
