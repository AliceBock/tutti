import { createContext, type ReactNode } from "react";

export const AgentReplyActionContext = createContext<
  ((reply: { id: string; text: string; turnId: string }) => ReactNode) | null
>(null);
