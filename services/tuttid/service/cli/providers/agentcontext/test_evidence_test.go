package agentcontext

import (
	"errors"
	"maps"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/workspace"
	workspacedata "github.com/tutti-os/tutti/services/tuttid/data/workspace"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
)

func TestEvidenceSessionScopeAndRevalidation(t *testing.T) {
	ctx := t.Context()
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s: %v", args, output, err)
		}
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "isolated.gitconfig"))
	git("init")
	commit := func() {
		git("-c", "commit.gpgsign=false", "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "snapshot")
	}
	commit()
	linked := filepath.Join(t.TempDir(), "linked")
	git("worktree", "add", "--detach", linked, "HEAD")
	store, err := workspacedata.OpenSQLiteStore(filepath.Join(t.TempDir(), "evidence.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err = store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, ws := range []string{"ws", "other"} {
		if err = store.Create(ctx, workspace.Summary{ID: ws, Name: ws}); err != nil {
			t.Fatal(err)
		}
	}
	clone := t.TempDir()
	git("clone", "--local", repo, clone)
	seed := func(ws, id, cwd string) {
		t.Helper()
		_, err := store.ReportSessionState(ctx, agentstore.SessionStateReport{
			WorkspaceID: ws, AgentSessionID: id, Cwd: cwd, AgentTargetID: "local:codex", Origin: "runtime", Provider: "codex", Kind: "root", Status: "active", OccurredAtUnixMS: 10,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("ws", "author", repo)
	seed("ws", "peer", linked)
	seed("ws", "clone", clone)
	seed("ws", "reader", repo)
	seed("other", "peer", linked)
	folder := t.TempDir()
	seed("ws", "ordinary", folder)
	seed("ws", "same", filepath.Join(folder, "."))
	seed("ws", "elsewhere", t.TempDir())
	seed("ws", "gone", filepath.Join(folder, "gone"))
	unborn := t.TempDir()
	git("init", unborn)
	seed("ws", "unborn", unborn)
	registry, err := cliservice.NewRegistryFromProviders(newTestProvider(fakeWorkspaceCatalog{}, nil).WithTestEvidence(store))
	if err != nil {
		t.Fatal(err)
	}
	registry.AgentSessionCapabilities = standardHandoffCapabilities{}
	caller := cliservice.InvokeContext{WorkspaceID: "ws", AgentSessionID: "author"}
	invoke := func(name string, args map[string]any, reject bool) map[string]any {
		t.Helper()
		out, err := registry.Invoke(ctx, cliservice.InvokeRequest{CommandID: "agent-context.agent." + name, Context: caller, Input: args})
		if reject && !errors.Is(err, cliservice.ErrInvalidInput) || !reject && err != nil {
			t.Fatalf("%s rejected=%v: %v %#v", name, reject, err, out.Value)
		}
		return out.Value
	}
	query := map[string]any{"case-id": "模块一:go test ./cli -run TestOne", "inputs": strings.Repeat("a", 64), "environment": strings.Repeat("b", 64)}
	check := func(args map[string]any, reason string) map[string]any {
		t.Helper()
		got := invoke("test-evidence", args, false)
		if got["reason"] != reason || got["reusable"] != (reason == "match") {
			t.Fatalf("want %s: %#v", reason, got)
		}
		return got
	}
	record := maps.Clone(query)
	record["preflight"] = check(query, "missing")["preflight"]
	record["result"] = "pass"
	record["evidence"] = "运行/1"
	for _, mode := range []cliservice.OutputMode{cliservice.OutputModeTable, cliservice.OutputModePlain} {
		_, err := registry.Invoke(ctx, cliservice.InvokeRequest{CommandID: "agent-context.agent.test-record", Context: caller, Input: record, OutputMode: mode})
		if err == nil {
			t.Fatalf("accepted unsupported output %q", mode)
		}
		if check(query, "missing")["preflight"] != record["preflight"] {
			t.Fatalf("%s consumed preflight", mode)
		}
	}
	for key, value := range map[string]string{"cwd": repo, "workspace-id": "other", "session-id": "peer", "evidence": "../secret", "case-id": "C:/secrets", "inputs": "unknown", "environment": strings.Repeat("c", 64), "result": "skip", "source-session-id": "spoof"} {
		bad := maps.Clone(record)
		bad[key] = value
		invoke("test-record", bad, true)
	}
	for _, ref := range []string{"raw log\nnext", "file:///secret", "C:/secret", "/etc/passwd", "run " + strings.Repeat("x", 161)} {
		bad := maps.Clone(record)
		bad["evidence"] = ref
		invoke("test-record", bad, true)
	}
	invoke("test-record", record, false)
	check(map[string]any{"case-id": query["case-id"]}, "unverified")
	summary := check(nil, "unverified")["items"].([]any)[0].(map[string]any)
	if summary["caseId"] != query["case-id"] || summary["head"] != nil || summary["inputs"] != nil || summary["environment"] != nil {
		t.Fatalf("unexpected discovery payload: %#v", summary)
	}
	caller.AgentSessionID = "peer"

	got := check(query, "match")
	item := got["items"].([]any)[0].(map[string]any)
	if got["scope"] != "repository" || item["sourceSessionId"] != "author" || item["evidence"] != "运行/1" || item["agentReported"] != true || item["inputs"] != query["inputs"] || item["environment"] != query["environment"] {
		t.Fatalf("wrong evidence: %#v", item)
	}
	caller.WorkspaceID = "other"
	check(query, "missing")
	caller.WorkspaceID = "ws"
	caller.AgentSessionID = "clone"
	check(query, "missing")
	caller.AgentSessionID = "reader"
	commit()
	check(query, "match")
	changed := maps.Clone(query)
	changed["inputs"] = strings.Repeat("c", 64)
	check(changed, "inputs_changed")
	changed = maps.Clone(query)
	changed["environment"] = strings.Repeat("d", 64)
	check(changed, "environment_changed")
	record["preflight"] = got["preflight"]
	invoke("test-record", record, true)
	record["preflight"] = check(query, "match")["preflight"]
	commit()
	invoke("test-record", record, true)
	record["preflight"] = check(query, "match")["preflight"]
	record["result"] = "fail"
	invoke("test-record", record, false)
	record["result"] = "pass"
	invoke("test-record", record, true)
	check(query, "failed")
	if rows := check(nil, "unverified")["items"].([]any); len(rows) != 1 || rows[0].(map[string]any)["result"] != "fail" {
		t.Fatalf("stale pass: %#v", rows)
	}
	caller.AgentSessionID = "ordinary"
	record["preflight"] = check(query, "missing")["preflight"]
	invoke("test-record", record, false)
	caller.AgentSessionID = "same"
	scoped := check(query, "match")
	if scoped["scope"] != "directory" || scoped["items"].([]any)[0].(map[string]any)["head"] != "" {
		t.Fatalf("directory scope: %#v", scoped)
	}
	caller.AgentSessionID = "elsewhere"
	check(query, "missing")
	for _, id := range []string{"gone", "unborn"} {
		caller.AgentSessionID = id
		invoke("test-evidence", query, true)
	}
	caller.AgentSessionID = "missing"
	invoke("test-evidence", query, true)
	caller.AgentSessionID = ""
	invoke("test-evidence", query, true)
}
