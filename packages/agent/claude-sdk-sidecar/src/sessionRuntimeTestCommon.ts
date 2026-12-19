import { homedir } from "node:os";
import { join } from "node:path";
import type { TestContext } from "node:test";
import assert from "node:assert/strict";

// os.homedir reads the platform environment directly on Windows.
export function isolateClaudeHome(t: TestContext, home: string): void {
  const isolated = {
    HOME: home,
    USERPROFILE: home,
    CLAUDE_CONFIG_DIR: join(home, ".claude")
  };
  for (const [key, value] of Object.entries(isolated)) {
    const previous = process.env[key];
    process.env[key] = value;
    t.after(() => {
      if (previous === undefined) delete process.env[key];
      else process.env[key] = previous;
    });
  }
  assert.equal(homedir(), home);
}

import type {
  Options as ClaudeQueryOptions,
  SDKMessage
} from "@anthropic-ai/claude-agent-sdk";

export type TestCanUseToolOptions = Parameters<
  NonNullable<ClaudeQueryOptions["canUseTool"]>
>[2];

export function testCanUseToolOptions(input: {
  agentID?: string;
  requestId: string;
  toolUseID: string;
}): TestCanUseToolOptions {
  return {
    signal: new AbortController().signal,
    ...(input.agentID ? { agentID: input.agentID } : {}),
    requestId: input.requestId,
    toolUseID: input.toolUseID
  } as TestCanUseToolOptions;
}

export function delegatedAgentToolUse(
  id: string,
  description: string
): SDKMessage {
  return {
    type: "assistant",
    uuid: `${id}-assistant`,
    parent_tool_use_id: null,
    session_id: "provider-session-1",
    message: {
      role: "assistant",
      content: [
        {
          type: "tool_use",
          id,
          name: "Agent",
          input: {
            description,
            prompt: description
          }
        }
      ]
    }
  } as unknown as SDKMessage;
}

export function delegatedAgentToolResult(
  id: string,
  agentId: string
): SDKMessage {
  return {
    type: "user",
    parent_tool_use_id: null,
    session_id: "provider-session-1",
    message: {
      role: "user",
      content: [
        {
          type: "tool_result",
          tool_use_id: id,
          content: `Async agent launched successfully\nagentId: ${agentId}\noutput_file: /tmp/${agentId}.output`
        }
      ]
    }
  } as unknown as SDKMessage;
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function consolidatedAssistant(
  uuid: string,
  id: string,
  content: Array<Record<string, unknown>>
): SDKMessage {
  return {
    type: "assistant",
    uuid,
    parent_tool_use_id: null,
    session_id: "provider-session-1",
    message: {
      id,
      role: "assistant",
      content
    }
  } as unknown as SDKMessage;
}
