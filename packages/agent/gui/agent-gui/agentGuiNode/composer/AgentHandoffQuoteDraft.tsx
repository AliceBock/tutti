import { Button, Textarea } from "@tutti-os/ui-system";
import { useState } from "react";
import type { WorkspaceLinkAction } from "../../../actions/workspaceLinkActions";
import { translate } from "../../../i18n";
import type {
  AgentComposerQuoteBlock,
  AgentComposerQuoteSource
} from "../model/agentGuiNodeTypes";

export function AgentHandoffQuoteDraft({
  quote,
  source,
  onTrim,
  onRemove,
  onLinkAction
}: {
  quote: AgentComposerQuoteBlock;
  source: AgentComposerQuoteSource;
  onTrim: (id: string, text: string) => void;
  onRemove?: () => void;
  onLinkAction?: (action: WorkspaceLinkAction) => void;
}) {
  const [selection, setSelection] = useState<{
    start: number;
    end: number;
  } | null>(null);
  const text = quote.text.replace(/\r\n?/gu, "\n");
  const isReference = Boolean(quote.replyReference || quote.sessionReference);
  const removeSelection = () => {
    if (!selection || isReference) return;
    onTrim(
      quote.id,
      text.slice(0, selection.start) + text.slice(selection.end)
    );
    setSelection(null);
  };

  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <div className="text-[var(--text-secondary)]">
        <span className="font-medium">
          {translate(
            quote.sessionReference
              ? "agentHost.agentGui.handoffBatchSessionSource"
              : quote.replyReference?.author === "user"
                ? "agentHost.agentGui.handoffBatchUserSource"
                : "agentHost.agentGui.handoffReplyAttribution",
            {
              agent: source.agentLabel
            }
          )}
        </span>
        {" · "}
        <span>{source.title}</span>
      </div>
      {!quote.sessionReference ? (
        <label className="flex flex-col gap-1.5 text-xs text-[var(--text-secondary)]">
          {translate(
            isReference
              ? quote.handoffBatchId
                ? "agentHost.agentGui.handoffBatchMessagePreview"
                : "agentHost.agentGui.handoffReplyReferencePreview"
              : "agentHost.agentGui.handoffReplyTrimLabel"
          )}
          <Textarea
            readOnly
            rows={5}
            value={text}
            className="min-h-20 resize-y whitespace-pre-wrap text-sm"
            onSelect={(event) => {
              const { selectionStart: start, selectionEnd: end } =
                event.currentTarget;
              setSelection(start < end ? { start, end } : null);
            }}
            onKeyDown={(event) => {
              if (
                event.nativeEvent.isComposing ||
                !selection ||
                (event.key !== "Backspace" && event.key !== "Delete")
              )
                return;
              event.preventDefault();
              removeSelection();
            }}
          />
        </label>
      ) : null}
      <div className="flex flex-wrap items-center gap-1">
        {!isReference ? (
          <Button
            type="button"
            size="sm"
            variant="secondary"
            disabled={!selection}
            onMouseDown={(event) => event.preventDefault()}
            onClick={removeSelection}
          >
            {translate("agentHost.agentGui.handoffReplyTrimSelection")}
          </Button>
        ) : null}
        {onRemove ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label={translate(
              "agentHost.agentGui.handoffBatchRemoveNamed",
              {
                source: source.title,
                message: text.slice(0, 80)
              }
            )}
            onClick={onRemove}
          >
            {translate("agentHost.agentGui.handoffBatchRemove")}
          </Button>
        ) : null}
        {onLinkAction ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() =>
              onLinkAction({
                type: "open-agent-session",
                replyReference: quote.replyReference,
                agentSessionId: source.agentSessionId,
                agentTargetId: source.agentTargetId,
                workspaceId: source.workspaceId,
                source: "handoff-quote"
              })
            }
          >
            {translate("agentHost.agentGui.handoffReplyOpenSource")}
          </Button>
        ) : null}
      </div>
      {quote.originalText !== undefined ? (
        <details>
          <summary className="cursor-pointer text-xs text-[var(--text-secondary)]">
            {translate("agentHost.agentGui.handoffReplyViewOriginal")}
          </summary>
          <p className="mt-1 whitespace-pre-wrap [overflow-wrap:anywhere]">
            {quote.originalText}
          </p>
        </details>
      ) : null}
    </div>
  );
}
