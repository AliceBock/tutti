package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

type fileChangesStore struct {
	HandoffSharingStore
	cwd string
}

func (s fileChangesStore) GetSession(_ context.Context, workspace, id string) (agentstore.Session, bool, error) {
	if workspace != "workspace" || id != "source" {
		return agentstore.Session{}, false, nil
	}
	return agentstore.Session{Cwd: s.cwd}, true, nil
}

func (s fileChangesStore) GetHandoffShared(_ context.Context, workspace, id string) (handoffsharing.Snapshot, error) {
	if workspace != "workspace" || id != "source" {
		return handoffsharing.Snapshot{}, handoffsharing.ErrGroupNotFound
	}
	return handoffsharing.Snapshot{ID: "group"}, nil
}

func TestHandoffFileChangesPreviewTracksOnlySourceVersion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required")
	}
	dir := filepath.Join(t.TempDir(), "Project Alpha")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		runGitForTest(t, dir, args...)
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "review")
	write("说明 file.txt", "first version")
	git("add", "说明 file.txt")
	git("-c", "user.name=Handoff Test", "-c", "user.email=handoff@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "first")
	sha, err := runGit(t.Context(), dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	sharing := HandoffSharing{Store: fileChangesStore{cwd: dir}}
	preview := func() handoffsharing.Commit {
		t.Helper()
		value, err := sharing.PreviewCommit(t.Context(), "workspace", "source")
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	write("private.txt", "private content")
	write("说明 file.txt", "changed content")
	write("new.txt", "staged content")
	git("add", "new.txt")
	record := preview()
	if record.SHA != strings.TrimSpace(sha) || record.Branch != "review" || record.Repository != "Project Alpha" {
		t.Fatalf("incorrect source: %+v", record)
	}
	got := record.FileChanges
	for _, want := range []string{record.SHA, `A "说明 file.txt"`, "Uncommitted", `.M "说明 file.txt"`, `A. "new.txt"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "private.txt") || strings.Contains(got, "content") {
		t.Fatalf("unexpected data in %q", got)
	}
	git("-c", "user.name=Handoff Test", "-c", "user.email=handoff@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qam", "second")
	second := preview()
	if second.SHA == record.SHA || !strings.Contains(second.FileChanges, second.SHA) ||
		!strings.Contains(second.FileChanges, `M "说明 file.txt"`) || strings.Contains(second.FileChanges, "Uncommitted") {
		t.Fatalf("expected only committed changes in updated preview: %+v", second)
	}
}

func TestHandoffFileChangesBoundsAndEscapesPaths(t *testing.T) {
	var names strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&names, "A\x00path\n%d\x00", i)
	}
	got := handoffChangeSummary("version", names.String(), nil)
	if strings.Count(got, "path") != 8 || strings.Contains(got, "path\n") || !strings.Contains(got, "4 more") {
		t.Fatalf("unbounded or ambiguous file metadata: %q", got)
	}
}
