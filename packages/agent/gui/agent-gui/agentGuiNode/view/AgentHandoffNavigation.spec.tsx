import {
  fireEvent,
  render,
  screen,
  within,
  waitFor
} from "@testing-library/react";
import type { AgentConversationVM } from "../../../shared/agentConversation/contracts/agentConversationVM";
import { useHandoffReplyJump } from "./useHandoffReplyJump";
import { useRef, useState } from "react";
import { expect, it, vi } from "vitest";
import { AgentHandoffDestinationLoader } from "../composer/agentHandoffDestinations";
import { useHandoffNavigation } from "./AgentHandoffNavigation";
import { AgentMessageBlock } from "../../../shared/agentConversation/components/AgentMessageBlock";
import { agentComposerQuotePromptContent } from "../model/agentComposerDraftQuotes";

const members = [
  { agentSessionId: "root", agentTargetId: "a", title: "Source", ordinal: 0 },
  {
    agentSessionId: "b",
    agentTargetId: "b",
    title: "Build",
    ordinal: 1,
    sourceSessionId: "root"
  },
  {
    agentSessionId: "c",
    agentTargetId: "c",
    title: "Review",
    ordinal: 1,
    sourceSessionId: "b"
  }
];
const load = vi.fn(async () => members);
const select = vi.fn();
const body = agentComposerQuotePromptContent(
  [
    {
      type: "quote",
      id: "q",
      text: "hidden",
      source: {
        agentSessionId: "b",
        workspaceId: "ws",
        title: "secret",
        agentLabel: "Build"
      },
      replyReference: { turnId: "t1", messageId: "m1" }
    }
  ],
  true
)[0]!.text!;
const loadOlder = vi.fn();
const detach = vi.fn();
function Harness({
  missing = false,
  virtual = false
}: {
  missing?: boolean;
  virtual?: boolean;
}) {
  const [active, setActive] = useState("c");
  const [older, setOlder] = useState(false);
  const timeline = useRef<HTMLDivElement>(null);
  const [visibleTurn, setVisibleTurn] = useState("t2");
  const virtualController = {
    current: virtual
      ? {
          agentSessionId: active,
          enabled: true,
          isAtEnd: () => false,
          scrollToOffset: vi.fn(),
          scrollToEnd: vi.fn(),
          scrollToTurn: setVisibleTurn
        }
      : null
  };
  function row(
    id: string,
    turnId: string,
    text: string,
    speaker: "user" | "assistant"
  ) {
    return {
      kind: "message" as const,
      id: "row-" + id,
      turnId,
      occurredAtUnixMs: null,
      speaker,
      thinking: [],
      messages: [
        {
          kind: "message-content" as const,
          id,
          turnId,
          body: text,
          presentationKind: "content" as const,
          occurredAtUnixMs: null,
          isTurnFinalText: speaker === "assistant" ? (true as const) : undefined
        }
      ]
    };
  }
  const rows =
    active === "c"
      ? [row("user", "new", "Review this change.\n\n" + body, "user")]
      : [
          ...(older
            ? [
                row(
                  "m1",
                  missing ? "wrong-turn" : "t1",
                  "First response",
                  "assistant"
                )
              ]
            : []),
          row("m2", "t2", "Latest response", "assistant")
        ];
  const conversation = {
    sourceDetail: { session: { agentSessionId: active } },
    rows
  } as unknown as AgentConversationVM;
  const nav = useHandoffNavigation({
    workspaceId: "ws",
    active,
    groupId: "g",
    targets: [],
    conversations: [],
    conversation,
    select(id) {
      select(id);
      setActive(id);
    }
  });
  useHandoffReplyJump({
    jump: nav.jump,
    conversation,
    detail: {
      availability: "ready",
      isLoadingMessages: false,
      isLoadingOlderMessages: false,
      hasOlderMessages: !older
    },
    timeline,
    controller: virtualController,
    loadOlder() {
      loadOlder();
      setOlder(true);
    },
    detach,
    unavailable: nav.unavailable
  });
  return (
    <>
      {nav.tabs}
      {nav.panel}
      {nav.alert}
      <output>
        {active} {nav.jump?.messageId}
      </output>
      <div ref={timeline}>
        {rows
          .filter(
            (item) =>
              !virtual || item.speaker === "user" || item.turnId === visibleTurn
          )
          .map((item) => (
            <AgentMessageBlock
              key={item.id}
              workspaceRoot={null}
              basePath=""
              thinkingLabel="Thinking"
              onLinkAction={nav.onLinkAction}
              row={item}
            />
          ))}
      </div>
    </>
  );
}
it("opens the original message from a sent reference and returns to its reader", async () => {
  const highlight = vi.fn();
  const original = HTMLElement.prototype.animate;
  HTMLElement.prototype.animate = highlight;
  try {
    render(
      <AgentHandoffDestinationLoader.Provider value={load}>
        <Harness />
      </AgentHandoffDestinationLoader.Provider>
    );
    await screen.findByRole("button", { name: "Review" });
    fireEvent.keyDown(screen.getByRole("link", { name: /Quoted from Build/ }), {
      key: "Enter"
    });
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).toBe("b m1")
    );
    await waitFor(() => expect(highlight).toHaveBeenCalledTimes(1));
    expect(highlight.mock.contexts[0]).toBe(
      screen.getByText("First response").closest("[data-handoff-message]")
    );
    expect(loadOlder).toHaveBeenCalledTimes(1);
    expect(detach).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByRole("status").textContent?.trim()).toBe("c");
    fireEvent.click(screen.getByRole("button", { name: "Forward" }));
    expect(select).toHaveBeenLastCalledWith("b");
    await waitFor(() => expect(highlight).toHaveBeenCalledTimes(2));
  } finally {
    HTMLElement.prototype.animate = original;
  }
});
it("reports a missing turn without jumping to the latest response", async () => {
  detach.mockClear();
  render(
    <AgentHandoffDestinationLoader.Provider value={load}>
      <Harness missing />
    </AgentHandoffDestinationLoader.Provider>
  );
  await screen.findByRole("button", { name: "Review" });
  fireEvent.click(screen.getByText(/Quoted from Build/));
  expect(await screen.findByRole("alert")).toBeTruthy();
  expect(detach).not.toHaveBeenCalled();
});
it("opens group members from the tree and tabs without issuing a handoff", async () => {
  render(
    <AgentHandoffDestinationLoader.Provider value={load}>
      <Harness />
    </AgentHandoffDestinationLoader.Provider>
  );
  fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
  const panel = screen.getByRole("complementary");
  expect(within(panel).getByText("Review this change.")).toBeTruthy();
  expect(within(panel).queryByText(/mention:\/\//)).toBeNull();
  fireEvent.click(within(panel).getByRole("button", { name: "Source" }));
  expect(select).toHaveBeenLastCalledWith("root");
  fireEvent.click(
    within(screen.getByRole("navigation")).getByRole("button", {
      name: "Review"
    })
  );
  expect(select).toHaveBeenLastCalledWith("c");
});

it("reveals an older reply outside the virtual viewport", async () => {
  render(
    <AgentHandoffDestinationLoader.Provider value={load}>
      <Harness virtual />
    </AgentHandoffDestinationLoader.Provider>
  );
  await screen.findByRole("button", { name: "Review" });
  fireEvent.click(screen.getByText(/Quoted from Build/));
  expect(await screen.findByText("First response")).toBeTruthy();
  expect(screen.queryByText("Latest response")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});
