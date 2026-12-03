import {
  basenameWorkspaceUserProjectPath,
  resolveWorkspaceUserProjectDisplayLabel
} from "@tutti-os/workspace-user-project/core";
import type { WorkspaceUserProject } from "@tutti-os/workspace-user-project/contracts";

export interface DesktopWorkspaceFileMentionEntry {
  displayName?: string | null;
  kind?: "directory" | "file" | (string & {});
  name?: string | null;
  path: string;
  contextLabel?: string;
}

export function presentDesktopWorkspaceFileMentionEntries(input: {
  changedPaths?: readonly string[];
  currentWorkspacePath?: string | null;
  entries: readonly DesktopWorkspaceFileMentionEntry[];
  projects: readonly WorkspaceUserProject[];
  searchRoot: string;
}): DesktopWorkspaceFileMentionEntry[] {
  const currentWorkspacePath = resolveCurrentWorkspacePath(
    input.currentWorkspacePath,
    input.projects
  );
  const changedPaths = new Set(
    (input.changedPaths ?? []).map((path) => comparablePath(path))
  );
  const presented = input.entries.map((entry, index) => ({
    entry: {
      ...entry,
      contextLabel: workspaceFileMentionContextLabel({
        currentWorkspacePath,
        entryPath: entry.path,
        projects: input.projects,
        searchRoot: input.searchRoot
      })
    },
    index,
    isChanged: changedPaths.has(comparablePath(entry.path)),
    isCurrentWorkspace:
      currentWorkspacePath.length > 0 &&
      isPathWithin(entry.path, currentWorkspacePath)
  }));

  // Active-worktree files come first. Inside the active worktree, modified or
  // untracked files outrank plan/spec Markdown, which outranks other Markdown;
  // the daemon's fuzzy order (the incoming index) breaks remaining ties.
  return [
    ...presented
      .filter((item) => item.isCurrentWorkspace)
      .sort(
        (left, right) =>
          Number(right.isChanged) - Number(left.isChanged) ||
          worktreeMentionPriority(left.entry.path) -
            worktreeMentionPriority(right.entry.path) ||
          left.index - right.index
      ),
    ...presented.filter((item) => !item.isCurrentWorkspace)
  ].map((item) => item.entry);
}

export function worktreeMentionPriority(path: string): number {
  if (isPlanOrSpecMarkdownPath(path)) {
    return 0;
  }
  if (isMarkdownPath(path)) {
    return 1;
  }
  return 2;
}

function isPlanOrSpecMarkdownPath(path: string): boolean {
  const normalized = normalizePath(path).toLowerCase();
  return (
    /\/docs\/(specs|plans)\//u.test(normalized) ||
    /^\/(docs\/)?(specs|plans)\//u.test(normalized)
  );
}

function isMarkdownPath(path: string): boolean {
  return /\.(md|mdx|markdown)$/iu.test(normalizePath(path));
}

function workspaceFileMentionContextLabel(input: {
  currentWorkspacePath: string;
  entryPath: string;
  projects: readonly WorkspaceUserProject[];
  searchRoot: string;
}): string {
  const relativeDirectory = relativeDirectoryFromSearchRoot(
    input.entryPath,
    input.searchRoot
  );
  const workspaceLabel = resolveOwningWorkspaceLabel(input);
  return [relativeDirectory, workspaceLabel].filter(Boolean).join(" · ");
}

function relativeDirectoryFromSearchRoot(path: string, root: string): string {
  const normalizedPath = normalizePath(path);
  const normalizedRoot = normalizePath(root);
  const directoryPath = dirname(normalizedPath);
  if (!normalizedRoot || !isPathWithin(directoryPath, normalizedRoot)) {
    return directoryPath || ".";
  }
  if (samePath(directoryPath, normalizedRoot)) {
    return ".";
  }
  return directoryPath.slice(normalizedRoot.length).replace(/^\/+/, "") || ".";
}

function resolveOwningWorkspaceLabel(input: {
  currentWorkspacePath: string;
  entryPath: string;
  projects: readonly WorkspaceUserProject[];
  searchRoot: string;
}): string {
  if (
    input.currentWorkspacePath &&
    isPathWithin(input.entryPath, input.currentWorkspacePath)
  ) {
    const currentProject = input.projects.find((project) =>
      samePath(project.path, input.currentWorkspacePath)
    );
    return currentProject
      ? resolveWorkspaceUserProjectDisplayLabel(currentProject)
      : basenameWorkspaceUserProjectPath(input.currentWorkspacePath);
  }

  const owningProject = findDesktopWorkspaceFileMentionProject(
    input.entryPath,
    input.projects
  );
  if (owningProject) {
    return resolveWorkspaceUserProjectDisplayLabel(owningProject);
  }
  return basenameWorkspaceUserProjectPath(input.searchRoot) || input.searchRoot;
}

function resolveCurrentWorkspacePath(
  currentWorkspacePath: string | null | undefined,
  _projects: readonly WorkspaceUserProject[]
): string {
  // Keep the exact session worktree boundary. Widening a nested worktree to a
  // parent registered project would tie main-checkout siblings with the active
  // worktree and defeat worktree-first ranking.
  return normalizePath(currentWorkspacePath);
}

export function resolveDesktopWorkspaceFileMentionScope(
  currentWorkspacePath: string | null | undefined,
  project?: WorkspaceUserProject
): string | undefined {
  const trimmed = currentWorkspacePath?.trim() ?? "";
  if (!trimmed) {
    return project?.path;
  }
  if (!project) {
    return trimmed;
  }
  if (samePath(trimmed, project.path)) {
    return project.path;
  }
  if (isPathWithin(trimmed, project.path)) {
    const normalizedSession = normalizePath(trimmed);
    const normalizedProject = normalizePath(project.path);
    const suffix = normalizedSession.slice(normalizedProject.length + 1);
    return suffix
      ? `${project.path.replace(/\/+$/u, "")}/${suffix}`
      : project.path;
  }
  return trimmed;
}

export function findDesktopWorkspaceFileMentionProject(
  path: string,
  projects: readonly WorkspaceUserProject[]
): WorkspaceUserProject | undefined {
  return projects
    .filter((project) => isPathWithin(path, project.path))
    .sort(
      (left, right) =>
        normalizePath(right.path).length - normalizePath(left.path).length
    )[0];
}

function dirname(path: string): string {
  const normalized = normalizePath(path);
  const separatorIndex = normalized.lastIndexOf("/");
  if (separatorIndex < 0) {
    return "";
  }
  if (separatorIndex === 0) {
    return "/";
  }
  return normalized.slice(0, separatorIndex);
}

function isPathWithin(path: string, root: string): boolean {
  const normalizedPath = comparablePath(path);
  const normalizedRoot = comparablePath(root);
  return (
    normalizedRoot.length > 0 &&
    (normalizedPath === normalizedRoot ||
      normalizedPath.startsWith(`${normalizedRoot}/`))
  );
}

function samePath(left: string, right: string): boolean {
  return comparablePath(left) === comparablePath(right);
}

function comparablePath(path: string): string {
  const normalized = normalizePath(path);
  return /^[A-Za-z]:\//u.test(normalized)
    ? normalized.toLowerCase()
    : normalized;
}

function normalizePath(path: string | null | undefined): string {
  const normalized =
    path
      ?.trim()
      .replaceAll("\\", "/")
      .replace(/^\/(?=[A-Za-z]:\/)/u, "") ?? "";
  if (normalized === "/" || /^[A-Za-z]:\/$/u.test(normalized)) {
    return normalized;
  }
  return normalized.replace(/\/+$/u, "");
}
