import {
  fireEvent,
  render,
  screen,
  waitFor,
  within
} from "@testing-library/react";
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
    expect(firstCard().getByText("First group B")).toBeInTheDocument();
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
    expect(secondCard.getByText("Second group B")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Show less" }));
    expect(onVisibleItemLimitChange).toHaveBeenLastCalledWith(
      "project:/alpha",
      5
    );
    rerender(renderProjectSectionElement(input));
    expect(screen.queryByText("Second group A")).toBeNull();
    expect(screen.queryByText("Second group B")).toBeNull();
    expect(firstCard().getByText("First group B")).toBeInTheDocument();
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
      expect(marker.parentElement).toHaveTextContent(title);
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
  onSelectConversation?: (id: string) => void;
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
          onConfirmDeleteConversation={() => {}}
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
          onToggleConversationPinned={() => {}}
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
