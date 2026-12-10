import type { JSX } from "react";
import { translate } from "../../../../i18n/index";
import { AgentCodeBlock } from "./code/AgentCodeBlock";
import { AgentUnifiedPatchViewer } from "./file-diff/AgentUnifiedPatchViewer";
import {
  stringValue,
  ToolMarkdownBlock,
  ToolSection,
  type AgentToolRendererProps
} from "./agentToolContentShared";
import {
  getFileChangePatchSource,
  getFileChangeRenderData,
  getToolCallFailureText
} from "./render-data/agentToolRenderData";

export function AgentEditContent({
  call,
  onLinkClick
}: AgentToolRendererProps): JSX.Element | null {
  "use memo";
  const files = getFileChangeRenderData(call);
  const [file] = files;
  const path =
    file?.path ??
    stringValue(call.input?.path) ??
    stringValue(call.input?.file_path) ??
    stringValue(call.input?.filePath) ??
    null;
  const patches = files.flatMap((candidate) => {
    const patch = getFileChangePatchSource(candidate);
    return patch ? [patch] : [];
  });
  const contentFiles = files.filter(
    (candidate) =>
      candidate.content !== null && getFileChangePatchSource(candidate) === null
  );
  const failureText = getToolCallFailureText(call);
  const hasRenderableContent =
    Boolean(failureText) ||
    Boolean(path && files.length === 0) ||
    patches.length > 0 ||
    contentFiles.length > 0;

  if (!hasRenderableContent) {
    return null;
  }

  return (
    <div className="workspace-agents-status-panel__detail-tool-body workspace-agents-status-panel__detail-tool-body--flat">
      {failureText ? (
        <ToolSection title={translate("agentHost.agentTool.details.error")}>
          <ToolMarkdownBlock
            content={failureText}
            onLinkClick={onLinkClick}
            collapsible
          />
        </ToolSection>
      ) : null}
      {path && files.length === 0 ? (
        <ToolMarkdownBlock content={path} onLinkClick={onLinkClick} />
      ) : null}
      {patches.map((patch) => (
        <AgentUnifiedPatchViewer
          key={`patch:${patch.path}`}
          {...patch}
          compact={patch.diffText !== undefined}
          collapsible
          flat
        />
      ))}
      {contentFiles.map((candidate) => (
        <AgentCodeBlock
          key={`content:${candidate.path}`}
          path={candidate.path}
          content={candidate.content!}
          language={candidate.language}
          showHeader={false}
          flat
        />
      ))}
    </div>
  );
}
