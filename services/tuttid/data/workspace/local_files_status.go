package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	workspacefiles "github.com/tutti-os/tutti/packages/workspace/files"
)

const (
	maxChangedSearchPaths  = 500
	changedPathsGitTimeout = 2 * time.Second
)

// changedLocalFilePaths returns the worktree's tracked modifications and
// untracked files as logical paths under the workspace root. The scope is the
// active search root (`within`), so a nested worktree reports its own status
// even when the workspace root is not itself a Git repository.
func changedLocalFilePaths(
	ctx context.Context,
	root workspacefiles.WorkspaceRoot,
	searchRootPath string,
) []string {
	commandCtx, cancel := context.WithTimeout(ctx, changedPathsGitTimeout)
	defer cancel()
	output, err := exec.CommandContext(
		commandCtx,
		"git", "-C", searchRootPath, "status", "--porcelain", "-z",
		"--untracked-files=all",
	).Output()
	if err != nil {
		return nil
	}
	topLevel := gitTopLevel(commandCtx, searchRootPath)
	if topLevel == "" {
		topLevel = searchRootPath
	}
	tokens := strings.Split(string(output), "\x00")
	changed := make([]string, 0, 16)
	seen := make(map[string]struct{}, 16)
	for index := 0; index < len(tokens); index++ {
		record := tokens[index]
		if len(record) < 4 {
			continue
		}
		status := record[:2]
		relativePath := strings.TrimSpace(record[3:])
		if status[0] == 'R' || status[0] == 'C' {
			// -z rename/copy entries carry the original path in the next token.
			index++
		}
		physicalPath := filepath.Join(topLevel, filepath.FromSlash(relativePath))
		// Git status covers the whole repository top level, which can sit above
		// the requested `within` search root. Keep only paths inside that scope
		// so a parent repository never leaks foreign changes into mentions.
		if _, within := relativePathWithinRoot(searchRootPath, physicalPath); !within {
			continue
		}
		logicalPath, ok := logicalPathWithinRoot(root, physicalPath)
		if !ok {
			continue
		}
		if _, exists := seen[logicalPath]; exists {
			continue
		}
		seen[logicalPath] = struct{}{}
		changed = append(changed, logicalPath)
		if len(changed) >= maxChangedSearchPaths {
			break
		}
	}
	return changed
}

func gitTopLevel(ctx context.Context, directory string) string {
	output, err := exec.CommandContext(
		ctx, "git", "-C", directory, "rev-parse", "--show-toplevel",
	).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// logicalPathWithinRoot maps a physical path to a workspace logical path. It
// returns false when the file falls outside the workspace root, so a Git
// top-level above the workspace never leaks foreign paths into mentions.
func logicalPathWithinRoot(
	root workspacefiles.WorkspaceRoot,
	physicalPath string,
) (string, bool) {
	physicalRoot := strings.TrimSpace(root.PhysicalRoot)
	if physicalRoot == "" {
		return "", false
	}
	absoluteRoot, err := filepath.Abs(physicalRoot)
	if err != nil {
		return "", false
	}
	relative, ok := relativePathWithinRoot(absoluteRoot, physicalPath)
	if !ok {
		return "", false
	}
	logicalRoot := workspacefiles.NormalizeLogicalRoot(root.LogicalRoot).String()
	prefix := strings.TrimSuffix(logicalRoot, "/")
	return prefix + "/" + filepath.ToSlash(relative), true
}

func relativePathWithinRoot(absoluteRoot, physicalPath string) (string, bool) {
	cleanedRoot := filepath.Clean(absoluteRoot)
	cleanedPath := filepath.Clean(physicalPath)
	if runtime.GOOS == "windows" {
		rootSlash := strings.TrimSuffix(filepath.ToSlash(cleanedRoot), "/")
		pathSlash := filepath.ToSlash(cleanedPath)
		lowerRoot := strings.ToLower(rootSlash)
		lowerPath := strings.ToLower(pathSlash)
		if lowerPath == lowerRoot {
			return ".", true
		}
		if strings.HasPrefix(lowerPath, lowerRoot+"/") {
			return pathSlash[len(rootSlash)+1:], true
		}
		return "", false
	}
	relative, err := filepath.Rel(cleanedRoot, cleanedPath)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return relative, true
}

// emptyQueryWorktreeEntries lists the worktree's changed files and plan/spec
// Markdown documents for an empty `@` query.
func emptyQueryWorktreeEntries(
	ctx context.Context,
	root workspacefiles.WorkspaceRoot,
	searchRootPath string,
	changedPaths []string,
	limit int,
) []workspacefiles.SearchEntry {
	entries := make([]workspacefiles.SearchEntry, 0, min(len(changedPaths), limit))
	seen := make(map[string]struct{}, len(changedPaths))
	appendEntry := func(logicalPath string) {
		if len(entries) >= limit {
			return
		}
		if _, exists := seen[logicalPath]; exists {
			return
		}
		physicalPath, ok := physicalPathForLogical(root, logicalPath)
		if !ok {
			return
		}
		info, err := os.Lstat(physicalPath)
		if err != nil || info.IsDir() {
			return
		}
		seen[logicalPath] = struct{}{}
		entries = append(entries, workspacefiles.SearchEntry{
			Kind:          workspacefiles.EntryKindFile,
			Name:          info.Name(),
			Path:          workspacefiles.LogicalPath(logicalPath),
			DirectoryPath: workspacefiles.LogicalPath(parentLogicalPath(logicalPath)),
		})
	}
	for _, changedPath := range changedPaths {
		appendEntry(changedPath)
	}
	for _, specPath := range planAndSpecMarkdownPaths(ctx, root, searchRootPath, limit) {
		appendEntry(specPath)
	}
	return entries
}

func physicalPathForLogical(
	root workspacefiles.WorkspaceRoot,
	logicalPath string,
) (string, bool) {
	logicalRoot := workspacefiles.NormalizeLogicalRoot(root.LogicalRoot).String()
	if !strings.HasPrefix(logicalPath, strings.TrimSuffix(logicalRoot, "/")+"/") {
		return "", false
	}
	relative := strings.TrimPrefix(logicalPath, strings.TrimSuffix(logicalRoot, "/")+"/")
	return filepath.Join(root.PhysicalRoot, filepath.FromSlash(relative)), true
}

func parentLogicalPath(logicalPath string) string {
	index := strings.LastIndex(logicalPath, "/")
	if index < 0 {
		return ""
	}
	return logicalPath[:index]
}

func planAndSpecMarkdownPaths(
	ctx context.Context,
	root workspacefiles.WorkspaceRoot,
	searchRootPath string,
	limit int,
) []string {
	logicalRoot := workspacefiles.NormalizeLogicalRoot(root.LogicalRoot).String()
	_ = logicalRoot
	paths := make([]string, 0, limit)
	for _, directory := range []string{"docs/specs", "docs/plans"} {
		walkRoot := filepath.Join(searchRootPath, filepath.FromSlash(directory))
		if _, err := os.Stat(walkRoot); err != nil {
			continue
		}
		_ = filepath.WalkDir(walkRoot, func(
			path string, entry os.DirEntry, walkErr error,
		) error {
			if walkErr != nil || ctx.Err() != nil {
				return nil
			}
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
				return nil
			}
			if logicalPath, ok := logicalPathWithinRoot(root, path); ok {
				paths = append(paths, logicalPath)
			}
			if len(paths) >= limit {
				return filepath.SkipAll
			}
			return nil
		})
		if len(paths) >= limit {
			break
		}
	}
	return paths
}
