import {
  fireEvent,
  render,
  screen,
  waitFor,
  within
} from "@testing-library/react";
import { AgentTargetPresentationProvider } from "../../../shared/AgentTargetPresentationContext";
import { TooltipProvider } from "@tutti-os/ui-system";
import { describe, expect, it, vi } from "vitest";
import type { AgentGUIViewLabels } from "./AgentGUINodeView.types";
import type { ConversationSection } from "../agentGuiNodeViewConversation";
import { AgentHandoffCreationProvider } from "./AgentHandoffCreateMenu";
import { AgentHandoffDestinationLoader } from "../composer/agentHandoffDestinations";
import { AgentGUIConversationRailSection } from "./AgentGUIConversationRailSection";
import { AgentGUIConversationRailSectionPresentationProvider } from "./agentGUIConversationRailSectionPresentationContext";

describe("AgentGUIConversationRailSection project pin presentation", () => {
  it("adds a clean session to the clicked card without switching to its source", async () => {
    const onHandoffConversation = vi.fn();
    const onSelectConversation = vi.fn();
    const target = {
      targetId: "codex-row",
      agentTargetId: "local:codex",
      provider: "codex",
      label: "Codex",
      ref: { kind: "agent-directory", provider: "codex" }
    } as const;
    const items = ["a", "b", "c", "d"].map((id, index) => ({
      ...conversation(id, id, "ready", 100 - index),
      handoffGroupId: index < 2 ? "first" : "second",
      latestHandoffMessageAtUnixMs: index + 1
    }));
    const { container } = render(
      <AgentHandoffDestinationLoader.Provider value={async () => []}>
        <AgentHandoffCreationProvider
          targets={[
            target,
            {
              ...target,
              targetId: "off",
              disabled: true,
              label: "Unavailable"
            }
          ]}
          onHandoffConversation={onHandoffConversation}
        >
          {renderProjectSectionElement({
            items,
            activeConversationId: "a",
            onSelectConversation,
            pinnedAtUnixMs: 0,
            onToggleProjectPinned: vi.fn()
          })}
        </AgentHandoffCreationProvider>
      </AgentHandoffDestinationLoader.Provider>
    );
    for (const [group, source] of [
      ["second", "d"],
      ["first", "a"]
    ] as const) {
      const card = container.querySelector<HTMLElement>(
        `[data-handoff-group-id="${group}"]`
      )!;
      const add = within(card).getByRole("button", {
        name: "New conversation"
      });
      fireEvent.pointerDown(add, { button: 0, ctrlKey: false });
      const item = await screen.findByRole("menuitem", { name: "Codex" });
      expect(
        screen.queryByRole("menuitem", { name: "Unavailable" })
      ).toBeNull();
      fireEvent.click(item);
      expect(onHandoffConversation).toHaveBeenLastCalledWith({
        agentTargetId: "local:codex",
        provider: "codex",
        createNewHandoffSession: true,
        sourceAgentSessionId: source,
        userProjectPath: "/alpha",
        draftPrompt: ""
      });
      await waitFor(() => expect(screen.queryByRole("menuitem")).toBeNull());
    }
    expect(onHandoffConversation).toHaveBeenCalledTimes(2);
    expect(onSelectConversation).not.toHaveBeenCalled();
  });

  it("keeps four shortcuts, opens overflow sessions and returns to the last viewed member", async () => {
    const onSelectConversation = vi.fn();
    const items = Array.from({ length: 7 }, (_, index) => ({
      ...conversation("s" + index, "Project", "ready", 100 - index),
      handoffGroupId: "compact",
      handoffOrdinal: index + 1,
      needsUserAction: index === 5,
      latestHandoffMessageAtUnixMs: 100 - index
    }));
    const input = {
      items,
      onSelectConversation,
      pinnedAtUnixMs: 0,
      onToggleProjectPinned: vi.fn()
    };
    const { container, rerender } = renderProjectSection(input);
    const card = within(
      container.querySelector<HTMLElement>('[data-handoff-group-id="compact"]')!
    );
    expect(card.getAllByText("Project")).toHaveLength(1);
    expect(card.getAllByRole("button", { name: /Project/ })).toHaveLength(5);
    expect(
      card.getByRole("button", { name: "Expand conversations" })
    ).toHaveAttribute("aria-expanded", "false");
    fireEvent.click(card.getByRole("button", { name: /Project \(1\)/ }));
    expect(onSelectConversation).toHaveBeenLastCalledWith("s1");
    expect(card.getByText("+3")).toHaveAttribute("data-status", "waiting");
    fireEvent.click(card.getByText("+3"));
    const popup = within(await screen.findByRole("dialog"));
    fireEvent.click(
      popup
        .getByTestId("agent-gui-conversation-item-s6")
        .querySelector("button")!
    );
    expect(onSelectConversation).toHaveBeenLastCalledWith("s6");
    expect(screen.queryByRole("dialog")).toBeNull();
    rerender(
      renderProjectSectionElement({ ...input, activeConversationId: "s6" })
    );
    expect(card.getByRole("button", { name: /Project \(6\)/ })).toHaveAttribute(
      "aria-current",
      "page"
    );
    rerender(
      renderProjectSectionElement({ ...input, activeConversationId: "outside" })
    );
    onSelectConversation.mockClear();
    fireEvent.click(card.getByText("Project"));
    expect(onSelectConversation).toHaveBeenCalledWith("s6");
    rerender(
      renderProjectSectionElement({ ...input, items: items.slice(0, 3) })
    );
    fireEvent.click(card.getByText("Project"));
    expect(onSelectConversation).toHaveBeenLastCalledWith("s0");
    fireEvent.click(card.getByRole("button", { name: "Conversations" }));
    expect(
      within(await screen.findByRole("dialog")).getByTestId(
        "agent-gui-conversation-item-s2"
      )
    ).toBeInTheDocument();
  });

  it("expands all group members inline and deletes one without selecting it or collapsing the group", async () => {
    const onConfirmDeleteConversation = vi.fn();
    const onSelectConversation = vi.fn();
    const items = Array.from({ length: 6 }, (_, index) => ({
      ...conversation("inline-" + index, "Project", "ready", 100 - index),
      handoffGroupId: "inline",
      handoffOrdinal: index + 1
    }));
    const input = {
      items,
      activeConversationId: "inline-0",
      onConfirmDeleteConversation,
      onSelectConversation,
      pinnedAtUnixMs: 0,
      onToggleProjectPinned: vi.fn()
    };
    const { rerender } = renderProjectSection(input);
    const toggle = screen.getByRole("button", { name: "Expand conversations" });
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.queryByRole("dialog")).toBeNull();
    const row = (id: number) =>
      screen.queryByTestId("agent-gui-conversation-item-inline-" + id);
    expect(row(0)).toBeInTheDocument();
    const last = row(5)!;
    fireEvent.pointerEnter(last);
    fireEvent.click(
      within(last).getByRole("button", { name: "Delete session" })
    );
    const dialog = within(
      await screen.findByRole("dialog", { name: "Delete session?" })
    );
    expect(dialog.getByText(/Project \(5\)/)).toBeTruthy();
    expect(onConfirmDeleteConversation).not.toHaveBeenCalled();
    fireEvent.click(dialog.getByRole("button", { name: "Delete session" }));
    expect(onConfirmDeleteConversation.mock.calls).toEqual([["inline-5"]]);
    expect(onSelectConversation).not.toHaveBeenCalled();
    rerender(
      renderProjectSectionElement({ ...input, items: items.slice(0, 5) })
    );
    expect(row(5)).toBeNull();
    expect(row(4)).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole("button", { name: "Collapse conversations" })
    );
    expect(row(4)).toBeNull();
    expect(
      screen.getByRole("button", { name: /Project \(1\)/ })
    ).toBeInTheDocument();
  });

  it("confirms only the requested shortcut or overflow session without selecting it", async () => {
    const onConfirmDeleteConversation = vi.fn();
    const onSelectConversation = vi.fn();
    renderProjectSection({
      items: Array.from({ length: 5 }, (_, index) => ({
        ...conversation("member-" + index, "Project", "ready", 100 - index),
        handoffGroupId: "delete-group",
        handoffOrdinal: index + 1
      })),
      activeConversationId: "member-0",
      onConfirmDeleteConversation,
      onSelectConversation,
      pinnedAtUnixMs: 0,
      onToggleProjectPinned: vi.fn()
    });
    fireEvent.contextMenu(
      screen.getByRole("button", { name: /Project \(1\)/ })
    );
    fireEvent.click(
      await screen.findByRole("menuitem", { name: "Delete session" })
    );
    const confirm = async () =>
      within(await screen.findByRole("dialog", { name: "Delete session?" }));
    expect((await confirm()).getByText(/Project \(1\)/)).toBeTruthy();
    fireEvent.click((await confirm()).getByRole("button", { name: "Cancel" }));
    expect(onConfirmDeleteConversation).not.toHaveBeenCalled();
    fireEvent.contextMenu(
      screen.getByRole("button", { name: /Project \(1\)/ })
    );
    fireEvent.click(
      await screen.findByRole("menuitem", { name: "Delete session" })
    );
    fireEvent.click(
      (await confirm()).getByRole("button", { name: "Delete session" })
    );
    expect(onConfirmDeleteConversation.mock.calls).toEqual([["member-1"]]);
    fireEvent.click(screen.getByText("+1"));
    const row = await screen.findByTestId(
      "agent-gui-conversation-item-member-4"
    );
    fireEvent.pointerEnter(row);
    fireEvent.click(
      within(row).getByRole("button", { name: "Delete session" })
    );
    const dialog = await confirm();
    expect(dialog.getByText(/Project \(4\)/)).toBeTruthy();
    fireEvent.click(dialog.getByRole("button", { name: "Delete session" }));
    expect(onConfirmDeleteConversation.mock.calls).toEqual([
      ["member-1"],
      ["member-4"]
    ]);
    expect(onSelectConversation).not.toHaveBeenCalled();
  });

  it("resumes the last active shortcut even when session storage rejects writes", () => {
    const blocked = vi
      .spyOn(Storage.prototype, "setItem")
      .mockImplementation(() => {
        throw new DOMException("storage unavailable");
      });
    try {
      const input = {
        items: ["last", "latest"].map((id, index) => ({
          ...conversation(id, "Storage", "ready", 100 + index),
          handoffGroupId: "blocked-storage",
          latestHandoffMessageAtUnixMs: 100 + index
        })),
        onSelectConversation: vi.fn(),
        pinnedAtUnixMs: 0,
        onToggleProjectPinned: vi.fn()
      };
      const { rerender } = renderProjectSection({
        ...input,
        activeConversationId: "last"
      });
      rerender(
        renderProjectSectionElement({
          ...input,
          activeConversationId: "outside"
        })
      );
      fireEvent.click(screen.getByRole("button", { name: "Storage" }));
      expect(input.onSelectConversation).toHaveBeenCalledWith("last");
    } finally {
      blocked.mockRestore();
    }
  });

  it("shows short names and live status on icons and keeps row actions in the popover", async () => {
    const key = "tutti:handoff-names:v1:workspace-1";
    const previous = localStorage.getItem(key);
    const onSelectConversation = vi.fn();
    const onToggleConversationPinned = vi.fn();
    try {
      localStorage.setItem(
        key,
        JSON.stringify([["test-y", { shortName: "Parser", task: "Backend" }]])
      );
      render(
        <AgentTargetPresentationProvider
          agentTargets={[
            {
              agentTargetId: "local:codex",
              name: "Codex",
              iconUrl: "codex.svg"
            }
          ]}
        >
          {renderProjectSectionElement({
            items: ["test-x", "test-y"].map((id, index) => ({
              ...conversation(id, "Project", "ready", Date.now()),
              handoffGroupId: "short",
              agentTargetId: "local:codex",
              handoffOrdinal: index + 1,
              hasUnreadCompletion: index === 1
            })),
            onSelectConversation,
            onToggleConversationPinned,
            pinnedAtUnixMs: 0,
            onToggleProjectPinned: vi.fn()
          })}
        </AgentTargetPresentationProvider>
      );
      const shortcut = screen.getByTitle(
        "Codex · Parser · Backend · Unread result"
      );
      expect(shortcut.querySelector("img")).toHaveAttribute("src", "codex.svg");
      expect(shortcut).toHaveAttribute("data-status", "unread");
      fireEvent.click(screen.getByRole("button", { name: "Conversations" }));
      const popup = within(await screen.findByRole("dialog"));
      const member = popup.getByTestId("agent-gui-conversation-item-test-y");
      expect(within(member).getByText("Parser")).toBeInTheDocument();
      fireEvent.pointerEnter(member);
      fireEvent.click(within(member).getByTestId("agent-gui-session-pin"));
      expect(onToggleConversationPinned).toHaveBeenCalledWith("test-y", true);
      expect(onSelectConversation).not.toHaveBeenCalled();
    } finally {
      if (previous === null) localStorage.removeItem(key);
      else localStorage.setItem(key, previous);
    }
  });

  it("shows more and less in whole cards even when group members straddle the row limit", () => {
    const firstGroup = [
      {
        ...conversation("first-a", "First group A", "ready", 80),
        handoffGroupId: "first-group"
      },
      {
        ...conversation("first-b", "First group B", "ready", 30),
        handoffGroupId: "first-group"
      }
    ];
    const secondGroup = [
      {
        ...conversation("second-a", "Second group A", "ready", 20),
        handoffGroupId: "second-group"
      },
      {
        ...conversation("second-b", "Second group B", "ready", 10),
        handoffGroupId: "second-group"
      }
    ];
    const onVisibleItemLimitChange = vi.fn();
    const input = {
      items: [
        firstGroup[0]!,
        ...[70, 60, 50, 40].map((time) =>
          conversation(`single-${time}`, `Single ${time}`, "ready", time)
        ),
        firstGroup[1]!,
        ...secondGroup
      ],
      onVisibleItemLimitChange,
      pinnedAtUnixMs: 0,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    };
    const { container, rerender } = renderProjectSection(input);
    const firstCard = () =>
      within(
        container.querySelector<HTMLElement>(
          '[data-handoff-group-id="first-group"]'
        )!
      );
    expect(firstCard().getByText("First group A")).toBeInTheDocument();
    expect(
      firstCard().getByRole("button", { name: /First group B/ })
    ).toBeInTheDocument();
    expect(screen.getByText("Single 40")).toBeInTheDocument();
    expect(screen.queryByText("Second group A")).toBeNull();
    expect(screen.queryByText("Second group B")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    expect(onVisibleItemLimitChange).toHaveBeenLastCalledWith(
      "project:/alpha",
      6
    );
    rerender(renderProjectSectionElement({ ...input, visibleItemLimit: 6 }));
    const secondCard = within(
      container.querySelector<HTMLElement>(
        '[data-handoff-group-id="second-group"]'
      )!
    );
    expect(secondCard.getByText("Second group A")).toBeInTheDocument();
    expect(
      secondCard.getByRole("button", { name: /Second group B/ })
    ).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Show less" }));
    expect(onVisibleItemLimitChange).toHaveBeenLastCalledWith(
      "project:/alpha",
      5
    );
    rerender(renderProjectSectionElement(input));
    expect(screen.queryByText("Second group A")).toBeNull();
    expect(screen.queryByText("Second group B")).toBeNull();
    expect(
      firstCard().getByRole("button", { name: /First group B/ })
    ).toBeInTheDocument();
  });

  it("moves the latest handoff message indicator on new messages instead of selection", () => {
    const a = {
      ...conversation("handoff-a", "Handoff A", "ready", 500),
      handoffGroupId: "handoff",
      latestHandoffMessageAtUnixMs: 100
    };
    const b = {
      ...conversation("handoff-b", "Handoff B", "ready", 400),
      handoffGroupId: "handoff",
      latestHandoffMessageAtUnixMs: 200
    };
    const input = {
      items: [a, b, conversation("unpaired", "Unpaired", "ready", 900)],
      pinnedAtUnixMs: 0,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    };
    const { rerender } = renderProjectSection(input);
    const markerLabel = "Latest conversation in handoff group";
    const expectMarkerOn = (title: string) => {
      const marker = screen.getByLabelText(markerLabel);
      expect(marker.closest("button")).toHaveAccessibleName(new RegExp(title));
    };

    expectMarkerOn("Handoff B");
    rerender(
      renderProjectSectionElement({ ...input, activeConversationId: a.id })
    );
    expectMarkerOn("Handoff B");
    rerender(
      renderProjectSectionElement({
        ...input,
        activeConversationId: a.id,
        items: [{ ...a, latestHandoffMessageAtUnixMs: 300 }, b, input.items[2]!]
      })
    );
    expectMarkerOn("Handoff A");
  });

  it("keeps every live conversation visible outside the history page", () => {
    renderProjectSection({
      items: [
        conversation("newest", "Newest", "ready", 30),
        conversation("running-a", "Running A", "working", 20),
        conversation("waiting-b", "Waiting B", "waiting", 10)
      ],
      pinnedAtUnixMs: 0,
      visibleItemLimit: 1,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    });

    expect(screen.getByText("Newest")).toBeInTheDocument();
    expect(screen.getByText("Running A")).toBeInTheDocument();
    expect(screen.getByText("Waiting B")).toBeInTheDocument();
  });
  it("requests an explicit no-project scope from the conversations section", () => {
    const onCreateConversation = vi.fn();
    renderProjectSection({
      onCreateConversation,
      pinnedAtUnixMs: 0,
      sectionKind: "conversations",
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    });

    fireEvent.click(screen.getByRole("button", { name: "New session" }));

    expect(onCreateConversation).toHaveBeenCalledWith({
      projectPath: null,
      source: "unscoped_section"
    });
  });

  it("renders pinned accessibility, empty state, ordered menu, and unpin action", async () => {
    const onToggleProjectPinned = vi.fn(() => Promise.resolve());
    renderProjectSection({
      pinnedAtUnixMs: 10,
      onToggleProjectPinned
    });

    expect(
      screen.getByRole("button", { name: "Pinned project: Alpha" })
    ).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText("No sessions")).toBeInTheDocument();

    fireEvent.pointerDown(
      screen.getByRole("button", { name: "Project actions" }),
      { button: 0, ctrlKey: false }
    );
    const menuItems = await screen.findAllByRole("menuitem");
    expect(menuItems.map((item) => item.textContent)).toEqual([
      "Open folder",
      "Unpin project",
      "Delete sessions",
      "Remove project"
    ]);
    fireEvent.click(screen.getByRole("menuitem", { name: "Unpin project" }));
    expect(onToggleProjectPinned).toHaveBeenCalledWith("alpha", false);
  });

  it("offers pin for an ordinary project", async () => {
    const onToggleProjectPinned = vi.fn(() => Promise.resolve());
    renderProjectSection({
      pinnedAtUnixMs: 0,
      searchActive: true,
      onToggleProjectPinned
    });

    fireEvent.pointerDown(
      screen.getByRole("button", { name: "Project actions" }),
      { button: 0, ctrlKey: false }
    );
    fireEvent.click(
      await screen.findByRole("menuitem", { name: "Pin project" })
    );
    expect(onToggleProjectPinned).toHaveBeenCalledWith("alpha", true);
  });

  it("locks the project menu for a shared user-project mutation", () => {
    renderProjectSection({
      pinnedAtUnixMs: 0,
      projectActionLocked: true,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    });

    expect(
      screen.getByRole("button", { name: "Project actions" })
    ).toBeDisabled();
  });

  it("mounts project menu content only while open", async () => {
    const onProjectMenuOpenChange = vi.fn();
    renderProjectSection({
      pinnedAtUnixMs: 0,
      onProjectMenuOpenChange,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    });

    expect(screen.queryByRole("menuitem")).toBeNull();
    fireEvent.pointerDown(
      screen.getByRole("button", { name: "Project actions" }),
      { button: 0, ctrlKey: false }
    );
    expect(
      await screen.findByRole("menuitem", { name: "Open folder" })
    ).toBeInTheDocument();

    fireEvent.keyDown(document, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("menuitem")).toBeNull());
    expect(onProjectMenuOpenChange).toHaveBeenNthCalledWith(1, true);
    expect(onProjectMenuOpenChange).toHaveBeenLastCalledWith(false);
  });

  it("updates only open menu availability when section locks change", async () => {
    const onToggleProjectPinned = vi.fn(() => Promise.resolve());
    const initialInput = {
      hasMore: true,
      pinnedAtUnixMs: 0,
      onToggleProjectPinned
    };
    const { rerender } = renderProjectSection(initialInput);
    const projectActionsButton = screen.getByRole("button", {
      name: "Project actions"
    });

    fireEvent.pointerDown(projectActionsButton, { button: 0, ctrlKey: false });
    const deleteItem = await screen.findByRole("menuitem", {
      name: "Delete sessions"
    });
    expect(deleteItem).not.toHaveAttribute("data-disabled");

    rerender(
      renderProjectSectionElement({
        ...initialInput,
        projectActionLocked: true,
        searchActive: true
      })
    );

    expect(projectActionsButton).toBeDisabled();
    expect(deleteItem).toHaveAttribute("data-disabled");
    expect(
      screen.getByRole("menuitem", { name: "Pin project" })
    ).toHaveAttribute("data-disabled");
    expect(
      screen.getByRole("menuitem", { name: "Remove project" })
    ).toHaveAttribute("data-disabled");
    expect(projectActionsButton).toBeDisabled();
    expect(projectActionsButton.isConnected).toBe(true);
  });

  it("restores native dragging after the presentation lock clears", () => {
    const onProjectDragStart = vi.fn();
    const initialInput = {
      pinnedAtUnixMs: 0,
      projectDragDisabled: true,
      onProjectDragStart,
      onToggleProjectPinned: vi.fn(() => Promise.resolve())
    };
    const { rerender } = renderProjectSection(initialInput);
    const section = screen.getByText("Alpha").closest("section");
    const header = section?.firstElementChild as HTMLElement;

    expect(header.draggable).toBe(false);
    rerender(
      renderProjectSectionElement({
        ...initialInput,
        projectDragDisabled: false
      })
    );

    const unlockedHeader = screen.getByText("Alpha").closest("section")
      ?.firstElementChild as HTMLElement;
    expect(unlockedHeader).toBe(header);
    expect(unlockedHeader.draggable).toBe(true);
    fireEvent.dragStart(unlockedHeader);
    expect(onProjectDragStart).toHaveBeenCalledTimes(1);
  });
});

function renderProjectSection(
  input: Parameters<typeof renderProjectSectionElement>[0]
) {
  return render(renderProjectSectionElement(input));
}

function renderProjectSectionElement(input: {
  onConfirmDeleteConversation?: (id?: string) => void;
  onSelectConversation?: (id: string) => void;
  onToggleConversationPinned?: (id: string, pinned: boolean) => void;
  activeConversationId?: string;
  hasMore?: boolean;
  items?: ConversationSection["items"];
  pinnedAtUnixMs: number;
  visibleItemLimit?: number;
  searchActive?: boolean;
  sectionKind?: "conversations" | "project";
  projectActionLocked?: boolean;
  projectDragDisabled?: boolean;
  onCreateConversation?: (options?: {
    projectPath?: string | null;
    source?: string;
  }) => void;
  onProjectDragStart?: (event: React.DragEvent<HTMLElement>) => void;
  onProjectMenuOpenChange?: (open: boolean) => void;
  onVisibleItemLimitChange?: (sectionId: string, limit: number) => void;
  onToggleProjectPinned: (projectId: string, pinned: boolean) => Promise<void>;
}) {
  return (
    <TooltipProvider>
      <AgentGUIConversationRailSectionPresentationProvider
        batchDeletionDisabled={
          (input.searchActive ?? false) || !(input.hasMore ?? false)
        }
        projectActionLocked={input.projectActionLocked ?? false}
        projectDragDisabled={input.projectDragDisabled ?? false}
      >
        <AgentGUIConversationRailSection
          activeConversation={null}
          activeConversationCountsTowardTotal={false}
          activeConversationId={input.activeConversationId ?? null}
          createConversationDisabled={false}
          isDeletingConversation={false}
          isLoadingMoreConversations={false}
          isProjectActionLocked={() => input.projectActionLocked ?? false}
          isRailInteractionLocked={() => false}
          isSectionCollapsed={false}
          labels={LABELS}
          pendingDeleteConversationId={null}
          projectDragging={false}
          projectDropIndicator={null}
          projectLabel={input.sectionKind === "conversations" ? "" : "Alpha"}
          projectPath={input.sectionKind === "conversations" ? "" : "/alpha"}
          registerItemElement={() => {}}
          section={{
            id:
              input.sectionKind === "conversations"
                ? "conversations"
                : "project:/alpha",
            items: input.items ?? [],
            kind: input.sectionKind ?? "project",
            label:
              input.sectionKind === "conversations" ? "Conversations" : "Alpha",
            project:
              input.sectionKind === "conversations"
                ? null
                : {
                    id: "alpha",
                    label: "Alpha",
                    path: "/alpha",
                    pinnedAtUnixMs: input.pinnedAtUnixMs,
                    sectionKey: "project:/alpha"
                  }
          }}
          sectionHasMore={input.hasMore ?? false}
          sectionTotalCount={
            (input.items?.length ?? 0) + (input.hasMore ? 1 : 0)
          }
          uiLanguage="en"
          visibleItemLimit={input.visibleItemLimit ?? 5}
          workspaceId="workspace-1"
          onCancelDeleteConversation={() => {}}
          onConfirmDeleteConversation={
            input.onConfirmDeleteConversation ?? (() => {})
          }
          onCreateConversation={input.onCreateConversation ?? (() => {})}
          onLoadMoreConversations={() => {}}
          onMarkConversationUnread={() => {}}
          onOpenProjectFiles={() => {}}
          onProjectDragEnd={() => {}}
          onProjectDragOver={() => {}}
          onProjectDragStart={(_, event) => input.onProjectDragStart?.(event)}
          onProjectMenuOpenChange={(_, open) =>
            input.onProjectMenuOpenChange?.(open)
          }
          onRequestDeleteConversation={() => {}}
          onRequestRenameConversation={() => {}}
          onRequestSectionBatchDeletion={() => {}}
          onRequestProjectRemoval={() => {}}
          onSelectConversation={input.onSelectConversation ?? (() => {})}
          onToggleConversationPinned={
            input.onToggleConversationPinned ?? (() => {})
          }
          onToggleProjectPinned={input.onToggleProjectPinned}
          onToggleProjectSectionCollapsed={() => {}}
          onVisibleItemLimitChange={
            input.onVisibleItemLimitChange ?? (() => {})
          }
        />
      </AgentGUIConversationRailSectionPresentationProvider>
    </TooltipProvider>
  );
}

function conversation(
  id: string,
  title: string,
  status: ConversationSection["items"][number]["status"],
  updatedAtUnixMs: number
): ConversationSection["items"][number] {
  return {
    id,
    provider: "codex",
    title,
    status,
    cwd: "/alpha",
    updatedAtUnixMs
  };
}

const LABELS = {
  deleteSession: "Delete session",
  sectionConversations: "Conversations",
  activityStatusWaiting: "Waiting for you",
  activityStatusUnread: "Unread result",
  batchDeleteProjectSessions: "Delete sessions",
  emptyProjectConversations: "No sessions",
  newConversation: "New session",
  pinProject: "Pin project",
  pinnedProjectAccessibleName: (label: string) => `Pinned project: ${label}`,
  projectSectionEdit: "New session",
  projectSectionMoreActions: "Project actions",
  projectSectionViewFiles: "Open folder",
  removeProject: "Remove project",
  relativeTimeDays: (count: number) => `${count}d`,
  relativeTimeHours: (count: number) => `${count}h`,
  relativeTimeJustNow: "now",
  relativeTimeMinutes: (count: number) => `${count}m`,
  relativeTimeMonths: (count: number) => `${count}mo`,
  relativeTimeYears: (count: number) => `${count}y`,
  showLessConversations: "Show less",
  showMoreConversations: "Show more",
  unpinProject: "Unpin project"
} as AgentGUIViewLabels;
