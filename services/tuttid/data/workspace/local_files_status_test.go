package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	workspacefiles "github.com/tutti-os/tutti/packages/workspace/files"
)

func TestChangedLocalFilePathsReportsModifiedAndUntrackedFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	rootDir := t.TempDir()
	runGit(t, rootDir, "init", "-q")
	runGit(t, rootDir, "config", "user.email", "test@example.com")
	runGit(t, rootDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(rootDir, "tracked.md"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, rootDir, "add", "tracked.md")
	runGit(t, rootDir, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(rootDir, "tracked.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, "docs", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "docs", "specs", "plan.md"), []byte("spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	changed := changedLocalFilePaths(
		context.Background(), localFilesRoot(rootDir), rootDir,
	)
	want := map[string]bool{
		"/workspace/tracked.md":         false,
		"/workspace/docs/specs/plan.md": false,
	}
	for _, path := range changed {
		if _, ok := want[path]; ok {
			want[path] = true
		}
	}
	for path, found := range want {
		if !found {
			t.Fatalf("changed paths %v are missing %q", changed, path)
		}
	}
}

func TestChangedLocalFilePathsDegradesOutsideARepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	rootDir := t.TempDir()
	if changed := changedLocalFilePaths(
		context.Background(), localFilesRoot(rootDir), rootDir,
	); len(changed) != 0 {
		t.Fatalf("changed paths = %v, want none outside a repository", changed)
	}
}

func TestLocalFilesAdapterReturnsChangedPathsOnlyWhenRequested(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	rootDir := t.TempDir()
	runGit(t, rootDir, "init", "-q")
	runGit(t, rootDir, "config", "user.email", "test@example.com")
	runGit(t, rootDir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(rootDir, "README.md"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, rootDir, "add", "README.md")
	runGit(t, rootDir, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(rootDir, "README.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	adapter := testLocalFilesAdapter(1)
	without, err := adapter.Search(
		context.Background(), localFilesRoot(rootDir),
		workspacefiles.SearchInput{
			Query: "README.md", Limit: 5,
			IncludeKinds: []workspacefiles.EntryKind{workspacefiles.EntryKindFile},
		},
	)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(without.ChangedPaths) != 0 {
		t.Fatalf("changed paths without request = %v", without.ChangedPaths)
	}

	with, err := adapter.Search(
		context.Background(), localFilesRoot(rootDir),
		workspacefiles.SearchInput{
			Query: "README.md", Limit: 5,
			IncludeKinds:        []workspacefiles.EntryKind{workspacefiles.EntryKindFile},
			IncludeChangedPaths: true,
		},
	)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(with.ChangedPaths) != 1 || with.ChangedPaths[0] != "/workspace/README.md" {
		t.Fatalf("changed paths = %v, want the modified README", with.ChangedPaths)
	}
}

func runGit(t *testing.T, directory string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func TestChangedLocalFilePathsScopesToWithinWorktree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	rootDir := t.TempDir()
	worktree := filepath.Join(rootDir, "worktree")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, worktree, "init", "-q")
	runGit(t, worktree, "config", "user.email", "test@example.com")
	runGit(t, worktree, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(worktree, "tracked.md"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, worktree, "add", "tracked.md")
	runGit(t, worktree, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(worktree, "tracked.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed := changedLocalFilePaths(
		context.Background(), localFilesRoot(rootDir), worktree,
	)
	if len(changed) != 1 || changed[0] != "/workspace/worktree/tracked.md" {
		t.Fatalf("changed paths = %v", changed)
	}
}

func TestLocalFilesAdapterEmptyQueryReturnsWorktreeHints(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is unavailable")
	}
	rootDir := t.TempDir()
	worktree := filepath.Join(rootDir, "worktree")
	specDir := filepath.Join(worktree, "docs", "specs")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, worktree, "init", "-q")
	runGit(t, worktree, "config", "user.email", "test@example.com")
	runGit(t, worktree, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(worktree, "README.md"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(specDir, "plan.md"), []byte("spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, worktree, "add", ".")
	runGit(t, worktree, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(worktree, "README.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	adapter := testLocalFilesAdapter(1)
	result, err := adapter.Search(
		context.Background(), localFilesRoot(rootDir),
		workspacefiles.SearchInput{
			Query: "", Limit: 10, IncludeChangedPaths: true,
			Within: "worktree",
		},
	)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	paths := make([]string, 0, len(result.Entries))
	for _, entry := range result.Entries {
		paths = append(paths, entry.Path.String())
	}
	foundChanged := false
	foundSpec := false
	for _, path := range paths {
		if path == "/workspace/worktree/README.md" {
			foundChanged = true
		}
		if path == "/workspace/worktree/docs/specs/plan.md" {
			foundSpec = true
		}
	}
	if !foundChanged || !foundSpec {
		t.Fatalf("empty-query worktree entries = %v, want changed README and spec plan", paths)
	}
	if len(result.ChangedPaths) != 1 ||
		result.ChangedPaths[0] != "/workspace/worktree/README.md" {
		t.Fatalf("changed paths = %v", result.ChangedPaths)
	}
}
