import { Component, useState, type JSX, type ReactNode } from "react";
import { createPatch } from "diff";
import { translate } from "../../../../../i18n/index";
import { workspaceFilePathBasename } from "../../../../../actions/workspaceFilePathCandidate";
import { AgentToolScrollArea } from "../AgentToolScrollArea";
import { AgentPathTailLabel } from "../AgentPathTailLabel";
import {
  parseAgentUnifiedDiffLines,
  parseAgentUnifiedDiffStats
} from "./agentUnifiedDiff";

const MAX_VISIBLE_LINES = 120;

type PatchSource =
  | { diffText: string; oldValue?: never; newValue?: never }
  | { diffText?: never; oldValue: string; newValue: string };

type PatchViewerProps = PatchSource & {
  path?: string | null;
  showHeader?: boolean;
  collapsible?: boolean;
  compact?: boolean;
  flat?: boolean;
};

export function AgentUnifiedPatchViewer(props: PatchViewerProps): JSX.Element {
  return (
    <PatchPreviewBoundary {...props}>
      <PatchPreview {...props} />
    </PatchPreviewBoundary>
  );
}

class PatchPreviewBoundary extends Component<
  PatchViewerProps & { children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError(): { failed: boolean } {
    return { failed: true };
  }

  componentDidUpdate(previous: PatchViewerProps): void {
    if (
      this.state.failed &&
      (previous.path !== this.props.path ||
        previous.diffText !== this.props.diffText ||
        previous.oldValue !== this.props.oldValue ||
        previous.newValue !== this.props.newValue)
    ) {
      this.setState({ failed: false });
    }
  }

  render(): ReactNode {
    return this.state.failed ? (
      <PatchPreviewStatus
        path={this.props.showHeader === false ? null : this.props.path}
      />
    ) : (
      this.props.children
    );
  }
}

function PatchPreviewStatus({ path }: { path?: string | null }): JSX.Element {
  return (
    <div
      role="status"
      className="px-3 py-2 text-[11px] text-[var(--text-secondary)]"
    >
      {path ? <AgentPathTailLabel path={path} fallback="" /> : null}
      <div>
        {translate("agentHost.agentTool.details.diffPreviewUnavailable")}
      </div>
    </div>
  );
}

function PatchPreview({
  path,
  diffText,
  oldValue,
  newValue,
  showHeader = true,
  collapsible = false,
  compact = false,
  flat = false
}: PatchViewerProps): JSX.Element | null {
  "use memo";
  const [expanded, setExpanded] = useState(false);
  const normalized =
    diffText === undefined
      ? patchFromSnapshots(path, oldValue, newValue)
      : diffText.replace(/\r?\n$/u, "");
  if (normalized === undefined) {
    return <PatchPreviewStatus path={showHeader ? path : null} />;
  }
  if (!normalized) {
    return null;
  }

  const lines = flat ? [] : visiblePatchLines(normalized, compact);
  const diffLines = flat ? parseAgentUnifiedDiffLines(normalized) : [];
  const stats = flat && showHeader ? parseAgentUnifiedDiffStats(normalized) : null;
  const fileLabel = fileNameFromPath(path) ?? path ?? "Patch";
  const lineCount = flat ? diffLines.length : lines.length;
  const showDisclosure = collapsible && lineCount > MAX_VISIBLE_LINES;
  const truncated = showDisclosure && !expanded;
  const visibleLines = truncated ? lines.slice(0, MAX_VISIBLE_LINES) : lines;
  const visibleDiffLines = truncated
    ? diffLines.slice(0, MAX_VISIBLE_LINES)
    : diffLines;
  const disclosureButton = showDisclosure ? (
    <button
      type="button"
      className="flex w-full items-center px-3 py-2 text-left text-[11px] font-medium text-[var(--tutti-purple)] transition-colors"
      onClick={() => setExpanded((value) => !value)}
    >
      {expanded
        ? translate("agentHost.agentTool.details.collapseContent")
        : translate("agentHost.agentTool.details.showFullDiff", {
            count: lineCount
          })}
    </button>
  ) : null;
  return (
    <div
      className={`workspace-agents-status-panel__detail-tool-diff overflow-hidden rounded-[8px] border border-[var(--line-2)] bg-[var(--background-panel)] ${
        flat ? "workspace-agents-status-panel__detail-tool-diff--flat" : ""
      }`}
    >
      {flat ? (
        <>
          {stats ? (
            <div
              className="flex items-center justify-between gap-3 border-b border-[var(--line-2)] bg-[var(--transparency-block)] px-3 py-1.5 text-[11px]"
              data-agent-diff-header="true"
            >
              <span
                className="truncate font-[var(--tsh-font-mono)] text-[var(--text-secondary)]"
                title={path ?? undefined}
              >
                {fileLabel}
              </span>
              <span className="inline-flex items-center gap-2 text-[11px] font-semibold">
                <span className="text-[var(--state-success)]">
                  +{stats.added}
                </span>
                <span className="text-[var(--state-danger)]">
                  -{stats.removed}
                </span>
              </span>
            </div>
          ) : null}
          <AgentToolScrollArea viewportClassName="agent-tool-diff__viewport">
            {visibleDiffLines.map((line) => (
              <div
                key={`${line.kind}:${line.oldLineNumber ?? "x"}:${line.newLineNumber ?? "x"}:${line.text}`}
                className={flatLineClassName(line.kind)}
              >
                <div className="select-none px-2.5 text-right text-[var(--text-tertiary)]">
                  {line.newLineNumber ?? line.oldLineNumber ?? ""}
                </div>
                <pre className="m-0 overflow-x-auto px-3 py-0 text-[var(--text-primary)]">
                  <code>{line.text || " "}</code>
                </pre>
              </div>
            ))}
            {disclosureButton}
          </AgentToolScrollArea>
        </>
      ) : (
        <>
          {showHeader ? (
            <div
              className="border-b border-[var(--line-2)] bg-[var(--transparency-block)] px-3 py-1.5 text-[11px] text-[var(--text-secondary)]"
              data-agent-diff-header="true"
            >
              <AgentPathTailLabel
                path={path}
                fallback="Patch"
                className="font-[var(--tsh-font-mono)]"
              />
            </div>
          ) : null}
          <AgentToolScrollArea viewportClassName="agent-tool-diff__viewport px-4 py-3 text-[11px] leading-5">
            {visibleLines.map((line, lineIndex) => (
              <div key={`${lineIndex + 1}:${line}`} className={lineClassName(line)}>
                {line || " "}
              </div>
            ))}
          </AgentToolScrollArea>
          {disclosureButton}
        </>
      )}
    </div>
  );
}

function patchFromSnapshots(
  path: string | null | undefined,
  oldValue: string,
  newValue: string
): string | undefined {
  const before = oldValue.replace(/\r\n?/gu, "\n");
  const after = newValue.replace(/\r\n?/gu, "\n");
  if (before === after) return "";
  return createPatch(path || "file", before, after, undefined, undefined, {
    context: 3,
    timeout: 75
  });
}

function fileNameFromPath(path: string | null | undefined): string | null {
  if (!path) {
    return null;
  }
  const normalized = path.trim();
  if (!normalized) {
    return null;
  }
  return workspaceFilePathBasename(normalized) || normalized;
}

function flatLineClassName(kind: "add" | "remove" | "context"): string {
  if (kind === "add") {
    return "grid grid-cols-[48px_minmax(0,1fr)] border-l-[2px] border-l-[var(--state-success)] bg-[color:color-mix(in_srgb,var(--state-success)_10%,transparent)] font-[var(--tsh-font-mono)] text-[11px] leading-6";
  }
  if (kind === "remove") {
    return "grid grid-cols-[48px_minmax(0,1fr)] border-l-[2px] border-l-[var(--state-danger)] bg-[color:color-mix(in_srgb,var(--state-danger)_10%,transparent)] font-[var(--tsh-font-mono)] text-[11px] leading-6";
  }
  return "agent-tool-diff__line grid grid-cols-[48px_minmax(0,1fr)] font-[var(--tsh-font-mono)] text-[11px] leading-6";
}

function visiblePatchLines(value: string, compact: boolean): string[] {
  const lines = value.split("\n");
  if (!compact) {
    return lines;
  }
  const firstHunkIndex = lines.findIndex((line) => line.startsWith("@@"));
  if (firstHunkIndex <= 0) {
    return lines;
  }
  return lines.slice(firstHunkIndex);
}

function lineClassName(line: string): string {
  if (line.startsWith("@@")) {
    return "border-y border-[var(--line-2)] bg-[var(--transparency-block)] px-2 py-1 text-[var(--text-secondary)]";
  }
  if (
    line.startsWith("diff --git") ||
    line.startsWith("index ") ||
    line.startsWith("--- ") ||
    line.startsWith("+++ ")
  ) {
    return "px-2 py-0.5 text-[var(--text-tertiary)]";
  }
  if (line.startsWith("+")) {
    return "bg-[color:color-mix(in_srgb,var(--state-success)_10%,transparent)] px-2 py-0.5 text-[var(--state-success)]";
  }
  if (line.startsWith("-")) {
    return "bg-[color:color-mix(in_srgb,var(--state-danger)_10%,transparent)] px-2 py-0.5 text-[var(--state-danger)]";
  }
  return "px-2 py-0.5 text-[var(--text-primary)]";
}
