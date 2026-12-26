import "@testing-library/jest-dom/vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import type { AgentGUIAgentTarget } from "../../../types";
import { AgentHandoffMenu } from "./AgentHandoffMenu";
import {
  AgentHandoffDestinationLoader,
  withAgentHandoffSource
} from "./agentHandoffDestinations";

beforeAll(() => {
  Object.defineProperties(HTMLElement.prototype, {
    hasPointerCapture: { configurable: true, value: () => false },
    releasePointerCapture: { configurable: true, value: () => undefined },
    setPointerCapture: { configurable: true, value: () => undefined }
  });
});

describe("AgentHandoffMenu", () => {
  it("shows its design-system tooltip without relying on a native title", async () => {
    render(
      <AgentHandoffMenu labels={labels} targets={targets} onSelect={vi.fn()} />
    );

    const trigger = screen.getByRole("button", { name: "Handoff" });
    expect(trigger).not.toHaveAttribute("title");

    fireEvent.pointerMove(trigger, {
      pointerType: "mouse"
    });

    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Hand off to another agent"
    );
  });

  it("does not create an empty tooltip when its tooltip label is blank", async () => {
    render(
      <AgentHandoffMenu
        labels={{ ...labels, tooltip: "   " }}
        targets={targets}
        onSelect={vi.fn()}
      />
    );

    const trigger = screen.getByRole("button", { name: "Handoff" });
    fireEvent.pointerMove(trigger, { pointerType: "mouse" });

    await new Promise((resolve) => setTimeout(resolve, 160));
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("renders self and shared ownership and selects the exact target", async () => {
    const onSelect = vi.fn();
    render(
      <AgentHandoffMenu
        labels={labels}
        showOwnershipLabels
        targets={targets}
        triggerLabel="Handoff"
        onSelect={onSelect}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Handoff" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });

    const options = await screen.findAllByRole("menuitem");
    expect(options).toHaveLength(3);
    const selfTarget = options[0]!;
    const sharedTarget = options[1]!;
    const offlineTarget = options[2]!;
    expect(selfTarget).toHaveTextContent("Research Codex");
    expect(sharedTarget).toHaveTextContent("Claude Code");
    expect(selfTarget).toBeEnabled();
    expect(sharedTarget).toBeEnabled();
    expect(within(selfTarget).getByText("My Agent")).toBeVisible();
    expect(within(selfTarget).getByText("From My Mac mini")).toBeVisible();
    expect(within(sharedTarget).getByText("Lin · Shared Agent")).toBeVisible();
    expect(
      within(sharedTarget).getByText("From Lin's MacBook Pro")
    ).toBeVisible();
    expect(offlineTarget).toHaveTextContent("Offline Agent");
    expect(offlineTarget).toHaveAttribute("aria-disabled", "true");

    fireEvent.pointerDown(sharedTarget, { button: 0, ctrlKey: false });
    fireEvent.click(sharedTarget);

    expect(onSelect).toHaveBeenCalledOnce();
    expect(onSelect).toHaveBeenCalledWith(targets[1]);
  });

  it("lists existing sessions at the root and creates from a submenu", async () => {
    const onSelect = vi.fn();
    const load = vi.fn(async () => [
      {
        agentSessionId: "session-1",
        agentTargetId: "target-self",
        title: "Study",
        ordinal: 1
      },
      {
        agentSessionId: "session-2",
        agentTargetId: "target-self",
        title: "Study",
        ordinal: 2
      }
    ]);
    render(
      <AgentHandoffDestinationLoader.Provider value={load}>
        {withAgentHandoffSource(
          "source",
          <AgentHandoffMenu
            labels={labels}
            targets={targets}
            onSelect={onSelect}
          />
        )}
      </AgentHandoffDestinationLoader.Provider>
    );
    const trigger = screen.getByRole("button", { name: "Handoff" });
    const open = () => fireEvent.keyDown(trigger, { key: "Enter" });
    const mouse = { button: 0, pointerType: "mouse", pointerId: 1 };
    fireEvent.pointerDown(trigger, mouse);
    const existing = await screen.findByRole("menuitem", {
      name: /Research Codex · Study \(1\)/
    });
    const other = screen.getByRole("menuitem", {
      name: /^Research Codex · Study From My Mac mini$/
    });
    // The list can appear under the pointer before the opening press ends.
    fireEvent.pointerUp(other, mouse);
    expect(onSelect).not.toHaveBeenCalled();
    expect(existing).toBeVisible();
    expect(
      screen.queryByRole("menuitem", { name: "Claude Code" })
    ).not.toBeInTheDocument();
    fireEvent.pointerDown(existing, mouse);
    fireEvent.pointerUp(existing, mouse);
    fireEvent.click(existing);
    expect(onSelect).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({
        agentTargetId: "target-self",
        destinationSessionId: "session-2"
      })
    );
    open();
    const plus = await screen.findByTestId("agent-gui-handoff-create-trigger");
    fireEvent.click(plus);
    const create = await screen.findByText("Claude Code");
    expect(plus).toHaveAttribute("aria-expanded", "true");
    expect(onSelect).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(create, { key: "Enter" });
    expect(onSelect).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({
        agentTargetId: "target-shared",
        createNewHandoffSession: true
      })
    );
    expect(onSelect.mock.calls[1]?.[0]).not.toHaveProperty(
      "destinationSessionId"
    );
  });
  it("hides ownership labels by default", async () => {
    render(
      <AgentHandoffMenu
        labels={labels}
        targets={targets.filter((target) => target.ownership === "self")}
        onSelect={vi.fn()}
      />
    );

    fireEvent.pointerDown(screen.getByRole("button", { name: "Handoff" }), {
      button: 0,
      ctrlKey: false,
      pointerType: "mouse"
    });

    const options = await screen.findAllByRole("menuitem");
    expect(options).toHaveLength(2);
    expect(screen.queryByText("My Agent")).not.toBeInTheDocument();
    expect(within(options[0]!).getByText("From My Mac mini")).toBeVisible();
  });

  it("supports an icon-only trigger and owns hover animation state", () => {
    const onParentClick = vi.fn();
    const { container } = render(
      <div onClick={onParentClick}>
        <AgentHandoffMenu
          iconOnly
          isolateTriggerEvents
          labels={labels}
          targets={targets.slice(0, 2)}
          onSelect={vi.fn()}
        />
      </div>
    );

    const trigger = screen.getByRole("button", { name: "Handoff" });
    expect(trigger).not.toHaveTextContent("Handoff");
    expect(
      container.querySelector(".agent-gui-node__composer-handoff-icon")
    ).not.toHaveAttribute("data-playing");

    fireEvent.mouseEnter(trigger);
    expect(
      container.querySelector(".agent-gui-node__composer-handoff-icon")
    ).toHaveAttribute("data-playing", "true");

    fireEvent.mouseLeave(trigger);
    expect(
      container.querySelector(".agent-gui-node__composer-handoff-icon")
    ).not.toHaveAttribute("data-playing");

    fireEvent.click(trigger);
    expect(onParentClick).not.toHaveBeenCalled();
  });
});

const labels = {
  action: "Handoff",
  deviceSource: (deviceLabel: string) => `From ${deviceLabel}`,
  menu: "Choose an agent for handoff",
  self: "My Agent",
  shared: "Shared Agent",
  tooltip: "Hand off to another agent"
};

const targets: readonly AgentGUIAgentTarget[] = [
  target({
    targetId: "target-self",
    label: "Research Codex",
    ownerDeviceLabel: "My Mac mini",
    ownership: "self"
  }),
  target({
    targetId: "target-shared",
    label: "Claude Code",
    ownerLabel: "Lin",
    ownerDeviceLabel: "Lin's MacBook Pro",
    ownership: "shared",
    badge: { iconUrl: "owner.png", label: "Lin" }
  }),
  target({
    targetId: "target-offline",
    label: "Offline Agent",
    ownership: "self",
    disabled: true
  })
];

function target(
  input: Pick<AgentGUIAgentTarget, "label" | "targetId"> &
    Partial<AgentGUIAgentTarget>
): AgentGUIAgentTarget {
  return {
    agentTargetId: input.targetId,
    provider: "codex",
    ref: { kind: "agent-directory", provider: "codex" },
    iconUrl: "agent.png",
    ...input
  };
}
