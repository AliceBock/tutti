import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, expect, it, vi } from "vitest";
import { translate } from "../../../i18n";
import type { AgentGUIAgentTarget } from "../../../types";
import { AgentMessageBlock } from "../../../shared/agentConversation/components/AgentMessageBlock";
import { AgentGUIReplyHandoff } from "./AgentGUIReplyHandoff";

beforeAll(() => {
  Object.defineProperties(HTMLElement.prototype, {
    hasPointerCapture: { configurable: true, value: () => false },
    releasePointerCapture: { configurable: true, value: () => undefined },
    setPointerCapture: { configurable: true, value: () => undefined }
  });
});

const source: AgentGUIAgentTarget = {
  targetId: "source-row",
  agentTargetId: "extension:source",
  provider: "codex",
  ref: { kind: "agent-directory", provider: "codex" },
  label: "Source agent"
};
const destination: AgentGUIAgentTarget = {
  ...source,
  targetId: "destination-row",
  agentTargetId: "extension:reviewer",
  label: "Review agent"
};

it("hands off only the reply whose footer opened the target picker", async () => {
  const onHandoff = vi.fn();
  render(
    <AgentGUIReplyHandoff
      labels={{
        handoffConversationMenu: "Choose an agent",
        handoffTargetDeviceSource: (device) => device,
        handoffTargetSelf: "My Agent",
        handoffTargetShared: "Shared Agent"
      }}
      onHandoff={onHandoff}
      sourceTarget={source}
      showOwnershipLabels={false}
      targets={[source, destination]}
    >
      {[
        "First answer",
        "Second answer",
        "Third answer",
        "Streaming fragment"
      ].map((body, index) => {
        const turnId = `turn-${index + 1}`;
        const settled = index < 3;
        return (
          <AgentMessageBlock
            key={turnId}
            workspaceRoot={null}
            basePath=""
            thinkingLabel="Thinking"
            row={{
              kind: "message",
              id: turnId,
              turnId,
              occurredAtUnixMs: null,
              speaker: "assistant",
              thinking: [],
              messages: [
                {
                  kind: "message-content",
                  id: `reply-${index + 1}`,
                  turnId,
                  body,
                  presentationKind: "content",
                  occurredAtUnixMs: null,
                  ...(settled ? { copyText: body, isTurnFinalText: true } : {})
                }
              ]
            }}
          />
        );
      })}
    </AgentGUIReplyHandoff>
  );

  const label = translate("agentHost.agentGui.handoffReply");
  expect(screen.getAllByRole("button", { name: label })).toHaveLength(3);
  const reply = screen
    .getByText("Second answer")
    .closest("[data-agent-message-footer]");
  expect(reply).toBeInstanceOf(HTMLElement);
  fireEvent.pointerDown(
    within(reply as HTMLElement).getByRole("button", { name: label }),
    {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    }
  );
  const option = await screen.findByRole("menuitem", { name: "Review agent" });
  expect(screen.queryByRole("menuitem", { name: "Source agent" })).toBeNull();
  expect(onHandoff).not.toHaveBeenCalled();
  fireEvent.click(option);
  expect(onHandoff).toHaveBeenCalledExactlyOnceWith(destination, {
    id: "reply-2",
    text: "Second answer",
    type: "quote",
    replyReference: {
      turnId: "turn-2",
      messageId: "reply-2"
    }
  });
});
