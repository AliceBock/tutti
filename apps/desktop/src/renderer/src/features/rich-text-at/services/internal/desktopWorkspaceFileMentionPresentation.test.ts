import assert from "node:assert/strict";
import test from "node:test";
import { presentDesktopWorkspaceFileMentionEntries } from "./desktopWorkspaceFileMentionPresentation.ts";

test("file mentions put current-workspace entries first and preserve source rank within each tier", () => {
  const entries = presentDesktopWorkspaceFileMentionEntries({
    currentWorkspacePath: "/Users/test/project/tutti",
    entries: [
      {
        displayName: "README.md",
        kind: "file",
        path: "/Users/test/project/other/docs/README.md"
      },
      {
        displayName: "README.md",
        kind: "file",
        path: "/Users/test/project/tutti/packages/gui/README.md"
      },
      {
        displayName: "README.md",
        kind: "file",
        path: "/Users/test/project/tutti/apps/desktop/README.md"
      }
    ],
    projects: [
      project("current", "Tutti", "/Users/test/project/tutti"),
      project("other", "Other", "/Users/test/project/other")
    ],
    searchRoot: "/Users/test"
  });

  assert.deepEqual(
    entries.map((entry) => [entry.path, entry.contextLabel]),
    [
      [
        "/Users/test/project/tutti/packages/gui/README.md",
        "project/tutti/packages/gui · Tutti"
      ],
      [
        "/Users/test/project/tutti/apps/desktop/README.md",
        "project/tutti/apps/desktop · Tutti"
      ],
      ["/Users/test/project/other/docs/README.md", "project/other/docs · Other"]
    ]
  );
});

test("file mentions prioritize a nested Windows worktree over other results in its parent project", () => {
  const mainCheckoutFile = "D:/code/tutti/README.md";
  const otherProjectFile = "D:/code/other/README.md";
  const worktreeFile = "d:/code/tutti/.worktrees/feature/README.md";
  const entries = presentDesktopWorkspaceFileMentionEntries({
    currentWorkspacePath: "D:\\code\\tutti\\.worktrees\\Feature",
    entries: [mainCheckoutFile, otherProjectFile, worktreeFile].map((path) => ({
      displayName: "README.md",
      kind: "file",
      path
    })),
    projects: [
      project("tutti", "Tutti", "D:/code/tutti"),
      project("other", "Other", "D:/code/other")
    ],
    searchRoot: "D:/code"
  });

  assert.deepEqual(
    entries.map((entry) => [entry.path, entry.contextLabel]),
    [
      [worktreeFile, "tutti/.worktrees/feature · Feature"],
      [mainCheckoutFile, "tutti · Tutti"],
      [otherProjectFile, "other · Other"]
    ]
  );
});

test("file mention context falls back to the search root workspace", () => {
  const [entry] = presentDesktopWorkspaceFileMentionEntries({
    entries: [
      {
        displayName: "notes.md",
        kind: "file",
        path: "/Users/test/Documents/notes.md"
      }
    ],
    projects: [],
    searchRoot: "/Users/test"
  });

  assert.equal(entry?.contextLabel, "Documents · test");
});

function project(id: string, label: string, path: string) {
  return {
    id,
    label,
    path,
    pinnedAtUnixMs: 0
  };
}
