package agent

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func TestHandoffSharedCommitUsesSourceGitAndExactGroup(t *testing.T) {
	for _, separate := range []bool{false, true} {
		name := "standard"
		if separate {
			name = "separate git directory"
		}
		t.Run(name, func(t *testing.T) {
			checkHandoffSharedCommit(t, separate)
		})
	}
}

func checkHandoffSharedCommit(t *testing.T, separate bool) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required")
	}
	ctx := t.Context()
	const workspace = "handoff-sharing"
	store := openTerminalAnalyticsIntegrationStore(t, workspace)
	repo := filepath.Join(t.TempDir(), "Project Alpha")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := runGit(ctx, repo, args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	args := []string{"init", "-q", "-b", "review"}
	if separate {
		args = append(args, "--separate-git-dir", filepath.Join(t.TempDir(), "central-assets"))
	}
	git(args...)
	commit := func(message string) {
		t.Helper()
		git("-c", "user.name=Handoff Test", "-c", "user.email=handoff@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", message)
	}
	commit("first")
	seed := func(id, target, cwd string) {
		t.Helper()
		_, err := store.ReportSessionState(ctx, agentstore.SessionStateReport{
			WorkspaceID: workspace, AgentSessionID: id, AgentTargetID: target,
			Origin: "runtime", Provider: "codex", Status: "completed", Cwd: cwd,
			OccurredAtUnixMS: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("source", "local:codex", repo)
	seed("unrelated", "local:codex", repo)
	target, err := store.ReserveAgentSessionHandoff(ctx, workspace, "source", "local:claude-code")
	if err != nil || target == "" {
		t.Fatalf("reserve target: %q, %v", target, err)
	}
	sharing := HandoffSharing{Store: store}
	if _, err := sharing.Read(ctx, workspace, "source"); !errors.Is(err, handoffsharing.ErrGroupNotFound) {
		t.Fatalf("uncreated destination formed a shared group: %v", err)
	}
	seed(target, "local:claude-code", t.TempDir())
	items := []handoffsharing.Material{
		{Kind: "decision", Title: "范围", Text: "仅本地提交"},
		{Kind: "artifact", Title: "Long report", AgentAuthored: true, Text: strings.Repeat("important detail ", 128)},
	}
	materials, err := store.SaveHandoffMaterials(ctx, workspace, "source", 0, items)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := sharing.ReadContext(ctx, workspace, "source", target)
	if err != nil || offer.Materials == nil {
		t.Fatalf("missing materials: %+v %v", offer, err)
	}
	block, err := sharing.ResolveContext(ctx, workspace, target, handoffsharing.ContextReference{SharedID: materials.ID, MaterialsRevision: materials.Revision})
	if err != nil || block == nil || block.Text != offer.MaterialText() || !strings.Contains(block.Text, "仅本地提交") ||
		strings.Contains(block.Text, "important detail") || !strings.Contains(block.Text, materials.Items[1].ID) || block.Source.Components["materials"] != materials.Revision {
		t.Fatalf("wrong resolved context: %+v, %v", block, err)
	}
	items[0].AgentAuthored = true
	if _, err := store.SaveHandoffMaterials(ctx, workspace, target, materials.Revision, items); !errors.Is(err, handoffsharing.ErrInvalidMaterials) {
		t.Fatalf("agent-authored decision accepted: %v", err)
	}
	first, err := sharing.PreviewCommit(ctx, workspace, "source")
	if err != nil {
		t.Fatal(err)
	}
	if first.Repository != "Project Alpha" || first.Branch != "review" || first.SHA != git("rev-parse", "HEAD") {
		t.Fatalf("unexpected commit preview: %+v", first)
	}
	saved, err := sharing.RecordCommit(ctx, workspace, "source", first, "Review this", 0)
	if err != nil || saved.ID == "" || saved.Commit == nil || saved.Commit.Revision != 1 {
		t.Fatalf("record first: %+v, %v", saved, err)
	}
	shared, err := sharing.Read(ctx, workspace, target)
	if err != nil || shared.ID != saved.ID || shared.Commit == nil || shared.Commit.Commit != first ||
		shared.Commit.Note != "Review this" || shared.Commit.SourceSessionID != "source" {
		t.Fatalf("read from the other directory: %+v, %v", shared, err)
	}
	if _, err := sharing.Read(ctx, workspace, "unrelated"); !errors.Is(err, handoffsharing.ErrGroupNotFound) {
		t.Fatalf("unrelated session could read shared data: %v", err)
	}
	commit("second")
	if _, err := sharing.RecordCommit(ctx, workspace, "source", first, "", 1); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("stale Git preview: %v", err)
	}
	second, err := sharing.PreviewCommit(ctx, workspace, "source")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sharing.RecordCommit(ctx, workspace, "source", second, "", 0); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("stale shared revision: %v", err)
	}
	updated, err := sharing.RecordCommit(ctx, workspace, "source", second, "", 1)
	if err != nil || updated.ID != saved.ID || updated.Commit == nil || updated.Commit.Revision != 2 || updated.Commit.SHA == first.SHA {
		t.Fatalf("record update: %+v, %v", updated, err)
	}
}
