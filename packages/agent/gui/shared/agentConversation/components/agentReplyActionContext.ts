import { createContext, type ReactNode } from "react";

export const AgentReplyActionContext = createContext<
  ((reply: { id: string; text: string }) => ReactNode) | null
>(null);
