import {
  fireEvent,
  render,
  screen,
  waitFor,
  within
} from "@testing-library/react";
import { memo, useContext, useState } from "react";
import { expect, it, vi } from "vitest";
import {
  normalizeAgentActivitySession,
  type AgentActivityMessage
} from "@tutti-os/agent-activity-core";
import { AgentMessageBatchActionContext } from "../../../shared/agentConversation/components/agentMessageBatchActionContext";
import type { AgentMessageRowVM } from "../../../shared/agentConversation/contracts/agentMessageRowVM";
import { AgentMessageBlock } from "../../../shared/agentConversation/components/AgentMessageBlock";
import { projectWorkspaceAgentMessagesToConversationVM } from "../../../shared/agentConversation/projection/workspaceAgentMessageProjection";
import { ComposerDraftAttachments } from "../composer/ComposerDraftAttachments";
import { useComposerDraftQuoteActions } from "../composer/useComposerDraftQuoteActions";
import {
  AgentHandoffDestinationLoader,
  withAgentHandoffSource
} from "../composer/agentHandoffDestinations";
import { resolveAgentGUIComposerAppendRequest } from "../controller/useAgentGUIComposerAppendRequest";
import {
  agentComposerDraftPrompt,
  agentComposerDraftQuotes,
  buildAgentComposerDraft,
  projectAgentComposerDraftSubmission
} from "../model/agentComposerDraft";
import { resolveAgentComposerDraftScopeKey } from "../model/agentComposerDraftScope";
import type { AgentComposerDraft } from "../model/agentGuiNodeTypes";
import { AgentGUIMessageBatchHandoff } from "./AgentGUIMessageBatchHandoff";
import type { AgentGUIBatchHandoff } from "./AgentGUIBatchHandoffMenu";

const source = {
  workspaceId: "workspace-1",
  agentSessionId: "source-session",
  agentTargetId: "source-agent",
  title: "Source chat",
  agentLabel: "Source agent"
};
const target = {
  targetId: "target-agent",
  agentTargetId: "target-agent",
  provider: "codex",
  ref: { kind: "agent-directory", provider: "codex" },
  label: "Target agent"
};
const targetSessionId = "target-session";
const labels = { menu: "Handoff destinations", self: "Self", shared: "Shared" };
const load = async () => [
  {
    agentSessionId: source.agentSessionId,
    title: source.title,
    ordinal: 0,
    agentTargetId: source.agentTargetId
  },
  {
    agentSessionId: targetSessionId,
    title: "Destination",
    ordinal: 0,
    agentTargetId: target.agentTargetId
  }
];

function message(
  messageId: string,
  turnId: string,
  version: number,
  role: "user" | "assistant",
  text: string,
  kind = "text"
): AgentActivityMessage {
  return {
    workspaceId: source.workspaceId,
    agentSessionId: source.agentSessionId,
    messageId,
    turnId,
    role,
    kind,
    status: "completed",
    payload: role === "user" ? { content: [{ type: "text", text }] } : { text },
    version,
    occurredAtUnixMs: version
  };
}

const conversation = projectWorkspaceAgentMessagesToConversationVM({
  activity: {
    id: "source-activity",
    sessionId: source.agentSessionId,
    agentName: source.agentLabel,
    agentProvider: "codex",
    status: "completed",
    title: source.title,
    latestActivitySummary: "",
    sortTimeUnixMs: 8,
    changedFiles: [],
    userId: "user-1",
    userName: "User",
    userAvatarUrl: ""
  },
  session: normalizeAgentActivitySession({
    workspaceId: source.workspaceId,
    agentSessionId: source.agentSessionId,
    provider: "codex",
    providerSessionId: "provider-source",
    cwd: "",
    title: source.title,
    createdAtUnixMs: 1,
    updatedAtUnixMs: 8,
    activeTurnId: null,
    latestTurnInteractions: [],
    pendingInteractions: []
  }),
  messages: [
    message(
      "client-submit:user:constraint",
      "turn-1",
      1,
      "user",
      "SOURCE CONSTRAINT"
    ),
    message("reply-1", "turn-1", 2, "assistant", "SAME ANSWER"),
    message("user-2", "turn-2", 3, "user", "INTERVENING PROMPT"),
    message(
      "private-2",
      "turn-2",
      4,
      "assistant",
      "PRIVATE REASONING",
      "reasoning"
    ),
    message("reply-2", "turn-2", 5, "assistant", "UNSELECTED REPLY"),
    message("user-3", "turn-3", 6, "user", "LATER QUESTION"),
    message("reply-3", "turn-3", 7, "assistant", "SAME ANSWER"),
    message("optimistic:user:pending", "turn-4", 0, "user", "PENDING MESSAGE"),
    message("seq:42", "turn-5", 9, "user", "SYNTHETIC SEQUENCE"),
    message("message:43", "turn-6", 10, "user", "SYNTHETIC MESSAGE"),
    message("optimistic:44", "turn-7", 11, "user", "OPTIMISTIC ID"),
    message(
      "client-submit:assistant:45",
      "turn-8",
      12,
      "assistant",
      "SYNTHETIC ASSISTANT"
    )
  ]
});

function Source({ onHandoff }: { onHandoff: AgentGUIBatchHandoff }) {
  return (
    <AgentHandoffDestinationLoader.Provider value={load}>
      {withAgentHandoffSource(
        source.agentSessionId,
        <AgentGUIMessageBatchHandoff
          conversation={conversation}
          labels={labels}
          onHandoff={onHandoff}
          source={source}
          targets={[target]}
          showOwnershipLabels={false}
        >
          {conversation.rows.flatMap((row) =>
            row.kind === "message"
              ? [
                  <section
                    key={row.id}
                    aria-label={row.messages[0]?.body || row.id}
                    data-row-id={row.id}
                  >
                    <AgentMessageBlock
                      workspaceRoot={null}
                      basePath=""
                      thinkingLabel="Thinking"
                      row={row}
                    />
                  </section>
                ]
              : []
          )}
        </AgentGUIMessageBatchHandoff>
      )}
    </AgentHandoffDestinationLoader.Provider>
  );
}

const MessageActionProbe = memo(function MessageActionProbe({
  row,
  onRender
}: {
  row: AgentMessageRowVM;
  onRender: () => void;
}) {
  const action = useContext(AgentMessageBatchActionContext);
  onRender();
  return action?.render(row, row.messages[0]!);
});

it("keeps unchanged message actions from rendering on unrelated transcript updates", () => {
  const onHandoff = vi.fn<AgentGUIBatchHandoff>(() => true);
  const onRender = vi.fn();
  const untouched = conversation.rows.find(
    (row): row is AgentMessageRowVM =>
      row.kind === "message" &&
      row.messages.some((message) => message.body === "SOURCE CONSTRAINT")
  )!;
  const snapshot = (text: string) => ({
    ...conversation,
    rows: conversation.rows.map((row) =>
      row.kind === "message" && row.messages[0]?.body === "UNSELECTED REPLY"
        ? { ...row, messages: [{ ...row.messages[0], body: text }] }
        : row
    )
  });
  const view = (text: string, shownSource = source) => (
    <AgentHandoffDestinationLoader.Provider value={load}>
      {withAgentHandoffSource(
        shownSource.agentSessionId,
        <AgentGUIMessageBatchHandoff
          conversation={snapshot(text)}
          labels={labels}
          onHandoff={onHandoff}
          source={{ ...shownSource }}
          targets={[target]}
          showOwnershipLabels={false}
        >
          <MessageActionProbe row={untouched} onRender={onRender} />
        </AgentGUIMessageBatchHandoff>
      )}
    </AgentHandoffDestinationLoader.Provider>
  );

  const rendered = render(view("first"));
  rendered.rerender(view("streamed"));
  expect(onRender).toHaveBeenCalledTimes(1);

  fireEvent.click(screen.getByRole("button", { name: "Select messages" }));
  expect(screen.getByRole("checkbox")).toHaveAttribute("aria-checked", "true");
  const selectedRenderCount = onRender.mock.calls.length;
  rendered.rerender(view("streamed again"));
  expect(onRender).toHaveBeenCalledTimes(selectedRenderCount);
  expect(screen.getByRole("checkbox")).toHaveAttribute("aria-checked", "true");

  rendered.rerender(
    view("streamed again", { ...source, agentSessionId: "other-session" })
  );
  expect(screen.queryByRole("checkbox")).toBeNull();
  rendered.rerender(view("streamed again"));
  expect(screen.getByRole("button", { name: "Select messages" })).toBeTruthy();
});

it("offers selection for a persisted user submission but never for synthesized message ids", () => {
  render(<Source onHandoff={() => true} />);
  expect(
    within(screen.getByRole("region", { name: "SOURCE CONSTRAINT" })).getByRole(
      "button",
      { name: "Select messages" }
    )
  ).toBeTruthy();
  for (const name of [
    "SYNTHETIC SEQUENCE",
    "SYNTHETIC MESSAGE",
    "OPTIMISTIC ID",
    "SYNTHETIC ASSISTANT"
  ]) {
    expect(
      within(screen.getByRole("region", { name })).queryByRole("button", {
        name: "Select messages"
      })
    ).toBeNull();
  }
});

function Destination({
  initial,
  onSend
}: {
  initial: AgentComposerDraft;
  onSend: (
    submission: ReturnType<typeof projectAgentComposerDraftSubmission>
  ) => void;
}) {
  const [draft, setDraft] = useState(initial);
  const actions = useComposerDraftQuoteActions(
    targetSessionId,
    (_key, update) => {
      setDraft(update);
      return null;
    }
  );
  return (
    <>
      <output>{agentComposerDraftPrompt(draft)}</output>
      <ComposerDraftAttachments
        draftImages={[]}
        draftLargeTexts={[]}
        draftQuotes={agentComposerDraftQuotes(draft)}
        removeLabel="Remove"
        onRemoveImage={() => undefined}
        onRemoveLargeText={() => undefined}
        onExpandLargeText={() => undefined}
        onTrimQuote={actions.trimDraftQuote}
        onRemoveQuote={actions.removeDraftQuote}
        onRemoveQuotes={actions.removeDraftQuotes}
      />
      <button
        type="button"
        onClick={() =>
          onSend(projectAgentComposerDraftSubmission({ draft, skills: [] }))
        }
      >
        Send
      </button>
    </>
  );
}

it("hands off nonadjacent persisted messages in transcript order and sends only the retained locators", async () => {
  const onHandoff = vi.fn<AgentGUIBatchHandoff>(() => true);
  const view = render(<Source onHandoff={onHandoff} />);
  expect(
    within(screen.getByRole("region", { name: "PENDING MESSAGE" })).queryByRole(
      "button",
      { name: "Select messages" }
    )
  ).toBeNull();
  const replies = screen.getAllByRole("region", { name: "SAME ANSWER" });
  expect(replies).toHaveLength(2);
  fireEvent.click(
    within(replies[1]!).getByRole("button", { name: "Select messages" })
  );
  fireEvent.click(within(replies[0]!).getByRole("checkbox"));
  fireEvent.click(
    within(screen.getByRole("region", { name: "SOURCE CONSTRAINT" })).getByRole(
      "checkbox"
    )
  );
  expect(screen.getByRole("status").textContent).toBe("3 messages selected");
  fireEvent.pointerDown(
    screen.getByRole("button", { name: "Transfer selection" }),
    { button: 0, ctrlKey: false }
  );
  fireEvent.click(await screen.findByRole("menuitem", { name: /Destination/ }));
  await waitFor(() => expect(onHandoff).toHaveBeenCalledOnce());
  const choice = onHandoff.mock.calls[0]!;
  expect(choice[0].destinationSessionId).toBe(targetSessionId);
  expect(choice[2].map((quote) => quote.replyReference)).toEqual([
    {
      turnId: "turn-1",
      messageId: "client-submit:user:constraint",
      author: "user"
    },
    { turnId: "turn-1", messageId: "reply-1", author: "assistant" },
    { turnId: "turn-3", messageId: "reply-3", author: "assistant" }
  ]);

  const onSend = vi.fn();
  const draftKey = resolveAgentComposerDraftScopeKey({
    agentSessionId: targetSessionId
  });
  const appended = resolveAgentGUIComposerAppendRequest({
    activeConversationId: targetSessionId,
    draftByScopeKey: {
      [draftKey]: buildAgentComposerDraft({ prompt: "Compare the evidence" })
    },
    handledSequence: null,
    request: { agentSessionId: targetSessionId, quotes: choice[2], sequence: 1 }
  });
  view.rerender(<Destination initial={appended!.nextDraft} onSend={onSend} />);
  expect(screen.getByText("Compare the evidence")).toBeTruthy();
  expect(onSend).not.toHaveBeenCalled();
  fireEvent.click(
    await screen.findByRole("button", { name: "3 handoff references" })
  );
  const previews = screen.getAllByRole("textbox", { name: "Message preview" });
  expect(
    previews.map((preview) => (preview as HTMLTextAreaElement).value)
  ).toEqual(["SOURCE CONSTRAINT", "SAME ANSWER", "SAME ANSWER"]);
  fireEvent.click(
    screen.getAllByRole("button", {
      name: /Remove reference from Source chat/
    })[1]!
  );
  expect(
    screen.getByRole("button", { name: "2 handoff references" })
  ).toBeTruthy();
  fireEvent.keyDown(screen.getByTestId("agent-gui-composer-quote-preview"), {
    key: "Escape"
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(onSend).toHaveBeenCalledOnce();
  const submission = onSend.mock.calls[0]![0];
  const provider = submission.content
    .map((block: { text?: string }) => block.text)
    .join("\n");
  expect(provider).toContain("Compare the evidence");
  expect(provider).toContain(
    "source-session / turn-1 / client-submit:user:constraint (user)"
  );
  expect(provider).toContain("source-session / turn-3 / reply-3 (assistant)");
  for (const omitted of [
    "SOURCE CONSTRAINT",
    "SAME ANSWER",
    "reply-1",
    "UNSELECTED REPLY",
    "PRIVATE REASONING"
  ]) {
    expect(JSON.stringify(submission)).not.toContain(omitted);
  }
});
