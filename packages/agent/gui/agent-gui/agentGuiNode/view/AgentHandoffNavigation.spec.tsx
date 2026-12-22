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
import type { AgentGUIBatchHandoff } from "./AgentGUIBatchHandoffMenu";
import { withAgentHandoffSource } from "../composer/agentHandoffDestinations";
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
it("opens deep groups as a tree and keeps the selection when switching layouts", async () => {
  const deep = [
    ...members,
    {
      ...members[1]!,
      agentSessionId: "d",
      sourceSessionId: "c",
      title: "Test"
    },
    { ...members[1]!, agentSessionId: "e", sourceSessionId: "d", title: "Ship" }
  ];
  render(
    <AgentHandoffDestinationLoader.Provider value={async () => deep}>
      <Harness />
    </AgentHandoffDestinationLoader.Provider>
  );
  const open = await screen.findByRole("button", { name: "Session map" });
  fireEvent.click(open);
  const map = within(screen.getByRole("complementary"));
  const button = (name: string) => map.getByRole("button", { name });
  fireEvent.click(button("Ship"), { ctrlKey: true });
  fireEvent.click(button("Show as list"));
  expect(button("Ship").getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(button("Show as tree"));
  expect(button("Ship").getAttribute("aria-pressed")).toBe("true");
  expect(screen.getByRole("status").textContent?.trim()).toBe("c");
  fireEvent.click(button("Show as list"));
  fireEvent.click(button("Close session map"));
  fireEvent.click(open);
  expect(
    within(screen.getByRole("complementary")).getByRole("button", {
      name: "Show as list"
    })
  ).toBeTruthy();
});
it.each(["tab", "map"])(
  "deletes the chosen %s member outside the rail page and drops stale destinations after removal",
  async (entry) => {
    const confirm = vi.fn();
    const navigate = vi.fn();
    function MapView({ deleted }: { deleted: Record<string, true> }) {
      const nav = useHandoffNavigation({
        workspaceId: "delete-test",
        active: "root",
        groupId: "group",
        targets: [],
        conversations: [],
        select: navigate,
        onConfirmDeleteConversation: confirm,
        deletedSessionIds: deleted
      });
      return (
        <>
          {nav.tabs}
          {nav.panel}
        </>
      );
    }
    const view = (deleted: Record<string, true>) => (
      <AgentHandoffDestinationLoader.Provider value={load}>
        <MapView deleted={deleted} />
      </AgentHandoffDestinationLoader.Provider>
    );
    const { rerender } = render(view({}));
    const tabs = within(await screen.findByRole("navigation"));
    if (entry === "map") {
      fireEvent.click(
        await screen.findByRole("button", { name: "Session map" })
      );
    }
    const surface =
      entry === "map" ? within(screen.getByRole("complementary")) : tabs;
    fireEvent.click(
      surface.getByRole("button", { name: "Delete session Build" })
    );
    const dialog = within(
      await screen.findByRole("dialog", { name: "Delete session?" })
    );
    expect(dialog.getByText(/Build/)).toBeTruthy();
    expect(confirm).not.toHaveBeenCalled();
    fireEvent.click(dialog.getByRole("button", { name: "Delete session" }));
    expect(confirm.mock.calls).toEqual([["b"]]);
    expect(surface.getByRole("button", { name: "Build" })).toBeTruthy();
    rerender(view({ b: true }));
    expect(screen.queryByRole("button", { name: "Build" })).toBeNull();
    expect(
      tabs.queryByRole("button", { name: "Delete session Build" })
    ).toBeNull();
    expect(surface.getByRole("button", { name: "Review" })).toBeTruthy();
    expect(surface.getByRole("button", { name: "Source" })).toHaveAttribute(
      "aria-current",
      "page"
    );
    expect(navigate).not.toHaveBeenCalled();
  }
);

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

it("keeps the Agent icon while tabs follow rail titles, map renames and clearing", async () => {
  const selectTab = vi.fn();
  const confirmDelete = vi.fn();
  const destinations = vi.fn(async () => [
    {
      agentSessionId: "a",
      agentTargetId: "codex",
      title: "Project",
      ordinal: 1
    },
    {
      agentSessionId: "b",
      agentTargetId: "codex",
      title: "Project",
      ordinal: 2
    }
  ]);
  function Tabs({ title }: { title: string }) {
    const nav = useHandoffNavigation({
      workspaceId: "tab-names",
      active: "a",
      groupId: "g",
      targets: [
        {
          targetId: "codex",
          label: "Codex",
          provider: "codex",
          ref: { kind: "agent-directory", provider: "codex" }
        }
      ],
      conversations: [
        {
          id: "b",
          title,
          provider: "codex",
          status: "ready",
          cwd: "/ws",
          updatedAtUnixMs: 1,
          handoffGroupId: "g",
          handoffOrdinal: 2
        }
      ],
      select: selectTab,
      onConfirmDeleteConversation: confirmDelete
    });
    return (
      <>
        {nav.tabs}
        {nav.panel}
      </>
    );
  }
  const view = (title: string) => (
    <AgentHandoffDestinationLoader.Provider value={destinations}>
      <Tabs title={title} />
    </AgentHandoffDestinationLoader.Provider>
  );
  const { rerender } = render(view("Project"));
  const tabs = within(await screen.findByRole("navigation"));
  const tab = (name: string) => tabs.getByRole("button", { name });
  expect(tab("Project").getAttribute("aria-current")).toBe("page");
  const button = tab("Project (1)");
  fireEvent.click(tab("Delete session Project (1)"));
  const deletion = within(
    await screen.findByRole("dialog", { name: "Delete session?" })
  );
  expect(deletion.getByText(/Codex \(1\)/)).toBeInTheDocument();
  fireEvent.click(deletion.getByRole("button", { name: "Cancel" }));
  expect(confirmDelete).not.toHaveBeenCalled();
  expect(selectTab).not.toHaveBeenCalled();
  const icon = button.querySelector("img")!.getAttribute("src");
  expect(icon).toBeTruthy();
  rerender(view("Build"));
  expect(tab("Build (1)")).toBe(button);
  expect(destinations).toHaveBeenCalledTimes(1);
  fireEvent.click(tab("Session map"));
  const panel = within(screen.getByRole("complementary"));
  fireEvent.click(panel.getByRole("button", { name: "Rename Codex (1)" }));
  fireEvent.change(panel.getByRole("textbox"), { target: { value: "Parser" } });
  fireEvent.click(panel.getByRole("button", { name: "Save" }));
  expect(tab("Parser")).toBe(button);
  expect(button.textContent).toBe("Parser");
  expect(button.querySelector("img")?.getAttribute("src")).toBe(icon);
  fireEvent.click(
    panel.getByRole("button", { name: "Rename Codex (1) · Parser" })
  );
  fireEvent.click(panel.getByRole("button", { name: "Clear" }));
  expect(tab("Build (1)").textContent).toBe("Build (1)");
  fireEvent.click(button);
  expect(selectTab).toHaveBeenLastCalledWith("b");
});

it("names a session and a range separately, preserving both across remounts", async () => {
  const mount = () =>
    render(
      <AgentHandoffDestinationLoader.Provider value={load}>
        <Harness />
      </AgentHandoffDestinationLoader.Provider>
    );
  const view = mount();
  fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
  const panel = within(screen.getByRole("complementary"));
  fireEvent.click(panel.getByRole("button", { name: "Rename Build" }));
  fireEvent.change(panel.getByRole("textbox"), { target: { value: "Parser" } });
  fireEvent.click(panel.getByRole("button", { name: "Save" }));
  fireEvent.click(panel.getByRole("button", { name: "Source" }), {
    ctrlKey: true
  });
  fireEvent.click(panel.getByRole("button", { name: "Build · Parser" }), {
    shiftKey: true
  });
  fireEvent.click(panel.getByRole("button", { name: "Set task name" }));
  fireEvent.change(panel.getByRole("textbox"), {
    target: { value: "Review fixes" }
  });
  fireEvent.click(panel.getByRole("button", { name: "Save" }));
  expect(screen.getByRole("status").textContent?.trim()).toBe("c");
  view.unmount();
  mount();
  const tabs = within(await screen.findByRole("navigation"));
  expect(tabs.getAllByText("Review fixes")).toHaveLength(2);
  expect(tabs.getByText("Parser")).toBeTruthy();
  expect(tabs.getByText("Review")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Session map" }));
  const map = within(screen.getByRole("complementary"));
  fireEvent.click(map.getByRole("button", { name: "Select" }));
  fireEvent.click(map.getByRole("button", { name: /^Build · Parser/ }));
  fireEvent.click(map.getByRole("button", { name: "Set task name" }));
  fireEvent.click(map.getByRole("button", { name: "Clear" }));
  expect(tabs.getAllByText("Review fixes")).toHaveLength(1);
  expect(tabs.getByText("Parser")).toBeTruthy();
  localStorage.removeItem("tutti:handoff-names:v1:ws");
});

it("batch renames a range without replacing its task, then clears only the selected names", async () => {
  const mount = () =>
    render(
      <AgentHandoffDestinationLoader.Provider value={load}>
        <Harness />
      </AgentHandoffDestinationLoader.Provider>
    );
  const view = mount();
  fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
  const panel = within(screen.getByRole("complementary"));
  const range = (suffix = "") => {
    fireEvent.click(panel.getByRole("button", { name: "Source" + suffix }), {
      ctrlKey: true
    });
    fireEvent.click(panel.getByRole("button", { name: "Build" + suffix }), {
      shiftKey: true
    });
  };
  const save = (value: string) => {
    fireEvent.change(panel.getByRole("textbox"), { target: { value } });
    fireEvent.click(panel.getByRole("button", { name: "Save" }));
  };
  range();
  fireEvent.click(panel.getByRole("button", { name: "Set task name" }));
  save("Release");
  range(" · Release");
  fireEvent.click(panel.getByRole("button", { name: "Rename selected" }));
  save("Parser");
  view.unmount();
  mount();
  const tabs = within(await screen.findByRole("navigation"));
  expect(
    tabs.getAllByRole("button", { name: "Parser · Release" })
  ).toHaveLength(2);
  expect(tabs.getByRole("button", { name: "Review" })).toHaveAttribute(
    "aria-current",
    "page"
  );
  fireEvent.click(tabs.getByRole("button", { name: "Session map" }));
  const map = within(screen.getByRole("complementary"));
  fireEvent.click(map.getByRole("button", { name: "Select" }));
  fireEvent.click(
    map.getByRole("button", { name: "Source · Parser · Release" })
  );
  fireEvent.click(map.getByRole("button", { name: "Rename selected" }));
  fireEvent.click(map.getByRole("button", { name: "Clear" }));
  expect(tabs.getByRole("button", { name: "Source · Release" })).toBeTruthy();
  expect(tabs.getByRole("button", { name: "Parser · Release" })).toBeTruthy();
  localStorage.removeItem("tutti:handoff-names:v1:ws");
});

it.each(["background", "card"])(
  "renames just the sessions boxed from the %s without switching",
  async (start) => {
    render(
      <AgentHandoffDestinationLoader.Provider value={load}>
        <Harness />
      </AgentHandoffDestinationLoader.Provider>
    );
    fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
    const root = screen.getByRole("complementary");
    const tree = root.querySelector<HTMLElement>(".ah-tree")!;
    const cards = tree.querySelectorAll<HTMLElement>("[data-map-member]");
    cards.forEach((card, i) => {
      card.getBoundingClientRect = () => new DOMRect(20, 20 + 60 * i, 100, 40);
    });
    const origin = start === "card" ? cards[0]! : tree;
    origin.setPointerCapture = vi.fn();
    fireEvent.pointerDown(origin, {
      button: 0,
      pointerType: "mouse",
      clientX: start === "card" ? 30 : 5,
      clientY: start === "card" ? 30 : 5,
      pointerId: 1
    });
    fireEvent.pointerMove(origin, { clientX: 80, clientY: 105, pointerId: 1 });
    fireEvent.pointerUp(origin, { clientX: 80, clientY: 105, pointerId: 1 });
    fireEvent.click(origin, { detail: 1 });
    expect(
      Array.from(cards, (card) => card.getAttribute("aria-pressed"))
    ).toEqual(["true", "true", "false"]);
    const panel = within(root);
    fireEvent.click(panel.getByRole("button", { name: "Rename selected" }));
    fireEvent.change(panel.getByRole("textbox", { name: "Short name" }), {
      target: { value: "Parser" }
    });
    fireEvent.click(panel.getByRole("button", { name: "Save" }));
    const tabs = within(screen.getByRole("navigation"));
    expect(tabs.getAllByRole("button", { name: "Parser" })).toHaveLength(2);
    expect(tabs.getByRole("button", { name: "Review" })).toHaveAttribute(
      "aria-current",
      "page"
    );
    expect(panel.getByRole("button", { name: "Source · Parser" })).toBeTruthy();
    expect(panel.getByRole("button", { name: "Build · Parser" })).toBeTruthy();
    localStorage.removeItem("tutti:handoff-names:v1:ws");
    expect(screen.getByRole("status").textContent?.trim()).toBe("c");
  }
);

it("discards a canceled box and still opens a session with a normal click", async () => {
  render(
    <AgentHandoffDestinationLoader.Provider value={load}>
      <Harness />
    </AgentHandoffDestinationLoader.Provider>
  );
  fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
  const map = within(screen.getByRole("complementary"));
  const card = map.getByRole("button", { name: "Source" });
  card.setPointerCapture = vi.fn();
  card.getBoundingClientRect = () => new DOMRect(0, 0, 120, 45);
  const press = {
    pointerId: 1,
    button: 0,
    pointerType: "mouse",
    clientX: 10,
    clientY: 10
  };
  fireEvent.pointerDown(card, press);
  fireEvent.pointerMove(card, { ...press, clientX: 80 });
  expect(card).toHaveAttribute("aria-pressed", "true");
  expect(map.queryByRole("button", { name: "Rename selected" })).toBeNull();
  fireEvent.pointerCancel(card, press);
  expect(card).not.toHaveAttribute("aria-pressed");
  fireEvent.pointerDown(card, press);
  fireEvent.pointerUp(card, { ...press, clientX: 11 });
  fireEvent.click(card, { detail: 1 });
  expect(screen.getByRole("status").textContent?.trim()).toBe("root");
});

it("transfers only the checked map sessions in tree order across layouts", async () => {
  const send = vi.fn<AgentGUIBatchHandoff>(() => true);
  const navigate = vi.fn();
  const destinations = async () =>
    members.map((member) =>
      member.agentSessionId === "root"
        ? member
        : { ...member, title: "Same title" }
    );
  function MapBatch({ deleted }: { deleted?: Record<string, true> }) {
    const nav = useHandoffNavigation({
      workspaceId: "ws",
      active: "root",
      groupId: "map-group",
      conversations: [],
      deletedSessionIds: deleted,
      targets: [
        {
          targetId: "new",
          provider: "codex",
          ref: { kind: "agent-directory", provider: "codex" },
          label: "New agent"
        }
      ],
      batchHandoff: send,
      batchMenuLabels: {
        menu: "Handoff destinations",
        self: "Self",
        shared: "Shared"
      },
      select: navigate
    });
    return withAgentHandoffSource(
      "root",
      <>
        {nav.tabs}
        {nav.panel}
      </>
    );
  }
  const mount = (deleted?: Record<string, true>) => (
    <AgentHandoffDestinationLoader.Provider value={destinations}>
      <MapBatch deleted={deleted} />
    </AgentHandoffDestinationLoader.Provider>
  );
  const { rerender } = render(mount());
  fireEvent.click(await screen.findByRole("button", { name: "Session map" }));
  const panel = within(screen.getByRole("complementary"));
  fireEvent.click(panel.getByRole("button", { name: "Select" }));
  const nodes = panel.getAllByRole("button", { name: "Same title" });
  fireEvent.click(nodes[1]!);
  expect(nodes[0]).toHaveAttribute("aria-pressed", "false");
  fireEvent.click(nodes[0]!);
  fireEvent.click(panel.getByRole("button", { name: "Show as list" }));
  for (const node of panel.getAllByRole("button", { name: "Same title" })) {
    expect(node).toHaveAttribute("aria-pressed", "true");
  }
  expect(navigate).not.toHaveBeenCalled();
  const trigger = panel.getByRole("button", { name: "Transfer selection" });
  fireEvent.keyDown(trigger, { key: "Enter" });
  expect(await screen.findByRole("menuitem", { name: "Source" })).toBeTruthy();
  expect(screen.queryByRole("menuitem", { name: /Same title/ })).toBeNull();
  fireEvent.click(
    await screen.findByTestId("agent-gui-handoff-create-trigger")
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: "New agent" }));
  await waitFor(() => expect(send).toHaveBeenCalledOnce());
  const choice = send.mock.calls[0]!;
  expect(choice[0].createNewHandoffSession).toBe(true);
  expect(choice[1]).toBe("root");
  expect(choice[2].map((quote) => quote.source?.agentSessionId)).toEqual([
    "b",
    "c"
  ]);

  fireEvent.click(await panel.findByRole("button", { name: "Select" }));
  for (const node of panel.getAllByRole("button", { name: "Same title" }))
    fireEvent.click(node);
  rerender(mount({ b: true }));
  expect(panel.getByRole("alert").textContent).toMatch(
    /selected source is unavailable/
  );
  expect(
    panel.getByRole("button", { name: "Transfer selection" })
  ).toBeDisabled();
  expect(send).toHaveBeenCalledOnce();
});
