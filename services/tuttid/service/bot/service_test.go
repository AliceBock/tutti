package bot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
	workspacedata "github.com/tutti-os/tutti/services/tuttid/data/workspace"
)

type testAgent struct {
	executed          chan Execution
	reports           chan bot.CallRecord
	progress          chan bot.CallRecord
	continued         chan bot.CallRecord
	authority         func() bool
	targetUnavailable func() bool
}

func (a testAgent) Scope(_ context.Context, workspaceID, source string) (bot.Scope, SourceAuthority, error) {
	scope := bot.Scope{WorkspaceID: workspaceID, Kind: "session", ID: source}
	switch source {
	case "":
		scope.Kind = "independent"
	case "a", "a-full", "b":
		scope.Kind, scope.ID = "handoff", "group-ab"
	case "c":
		scope.Kind, scope.ID = "handoff", "group-c"
	}
	return scope, SourceAuthority{FullAccess: source == "a-full" && (a.authority == nil || a.authority())}, nil
}

func (a testAgent) ListTargets(context.Context, string) ([]TargetChoice, error) { return nil, nil }
func (a testAgent) ResolveTarget(_ context.Context, _ string, id string) (Target, error) {
	if a.targetUnavailable != nil && a.targetUnavailable() {
		return Target{}, bot.ErrInvalid
	}
	return Target{Provider: strings.TrimPrefix(id, "local:"), HarnessID: id}, nil
}

func (a testAgent) Reference(ctx context.Context, scope bot.Scope, ref bot.Reference) (string, error) {
	owner, _, _ := a.Scope(ctx, scope.WorkspaceID, ref.SessionID)
	if owner != scope || ref.MessageID != "old-reply" {
		return "", bot.ErrInvalid
	}
	return "Selected fact: 17 mm", nil
}

func (a testAgent) Execute(ctx context.Context, input Execution) (string, error) {
	a.executed <- input
	if input.Call.Prompt == "wait for cancellation" {
		<-ctx.Done()
		return "", ctx.Err()
	}
	if input.Call.Prompt == "runtime failure" {
		return "", errors.New("agent runtime failed")
	}
	return "Observed: " + input.Prompt, nil
}

func (a testAgent) Continue(_ context.Context, call bot.CallRecord) error {
	a.continued <- call
	return nil
}

func (a testAgent) Report(_ context.Context, call bot.CallRecord) error {
	if call.Status == "running" {
		a.progress <- call
		return nil
	}
	a.reports <- call
	return nil
}

func newBotTest(t *testing.T) (*Service, testAgent, string) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "isolated.db")
	store, err := workspacedata.OpenSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	agent := testAgent{executed: make(chan Execution, 32), reports: make(chan bot.CallRecord, 32), progress: make(chan bot.CallRecord, 32), continued: make(chan bot.CallRecord, 32)}
	service := New(ctx, store, agent)
	service.MemoryStateDir = t.TempDir()
	t.Cleanup(service.Close)
	return service, agent, path
}

func receive[T any](t *testing.T, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Bot result")
		var zero T
		return zero
	}
}

func TestBotCallsReuseOnlyTheirScopeAndPermissionRevision(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{AllowReferences: true}, 0, "", nil)
	if err == nil || def.ID != "" {
		t.Fatal("empty definition unexpectedly accepted")
	}
	def, err = service.Save(ctx, "ws", bot.Definition{AllowReferences: true}, 0, "", map[string]string{
		"bot.json": `{"name":"Architecture","agent":"codex","model":"review-model","reasoningEffort":"high"}`,
		"SOUL.md":  "Review evidence.", "MEMORY.md": "Private imported memory.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if def.Model != "review-model" || def.Instructions != "Review evidence." || def.Permission != "read-only" {
		t.Fatalf("import: %#v", def)
	}

	first := bot.CallInput{ID: "call-a", SourceSessionID: "a", Prompt: "Check selected dimensions",
		References: []bot.Reference{{MessageID: "old-reply"}}}
	start := func(input bot.CallInput) Execution {
		t.Helper()
		if _, err := service.Start(ctx, "ws", def.ID, input); err != nil {
			t.Fatal(err)
		}
		exec := receive(t, agent.executed)
		if input.SourceSessionID != "" {
			settled := receive(t, agent.reports)
			if settled.SourceSessionID != input.SourceSessionID || settled.Status != "completed" {
				t.Fatalf("settled: %#v", settled)
			}
		}
		return exec
	}
	a := start(first)
	if a.Permission != "read-only" || !strings.Contains(a.Prompt, "Selected fact: 17 mm") ||
		strings.Contains(a.Prompt, "Private imported memory") {
		t.Fatalf("incorrect Bot context: %#v", a)
	}
	replay, err := service.Start(ctx, "ws", def.ID, first)
	if err != nil || replay.Status != "completed" {
		t.Fatalf("retry = %#v, %v", replay, err)
	}
	b := start(bot.CallInput{ID: "call-b", SourceSessionID: "b", Prompt: "Follow up"})
	c := start(bot.CallInput{ID: "call-c", SourceSessionID: "c", Prompt: "Follow up"})
	if a.Call.TargetSessionID != b.Call.TargetSessionID || a.Call.TargetSessionID == c.Call.TargetSessionID {
		t.Fatal("group reuse or cross-group isolation failed")
	}
	_, err = service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "foreign", SourceSessionID: "c", Prompt: "Read A",
		References: []bot.Reference{{SessionID: "a", MessageID: "old-reply"}}})
	if !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("cross-group reference: %v", err)
	}

	def.AllowReferences = false
	def, err = service.Save(ctx, "ws", def, def.Revision, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	d := start(bot.CallInput{ID: "call-new-permission", SourceSessionID: "a", Prompt: "Check again"})
	if d.Call.TargetSessionID == a.Call.TargetSessionID {
		t.Fatal("permission reduction resumed the old provider session")
	}
	aCalls, err := service.ListCalls(ctx, "ws", def.ID, "a")
	if err != nil || len(aCalls) != 2 {
		t.Fatalf("source calls = %#v, %v", aCalls, err)
	}
	if len(agent.continued) != 0 || len(agent.executed) != 0 {
		t.Fatal("ordinary calls or replay sent an extra turn")
	}
}

type botFixtureMaterials struct{}

func (botFixtureMaterials) GetHandoffMaterials(context.Context, string, string) (handoffsharing.Materials, error) {
	return handoffsharing.Materials{GroupID: "group-ab", Items: []handoffsharing.Material{
		{Kind: "decision", Title: "Shared fixture", Text: "Handoff decision marker", SourceSessionID: "b", Revision: 1},
	}}, nil
}

func (botFixtureMaterials) SaveHandoffMaterials(context.Context, string, string, int, []handoffsharing.Material) (handoffsharing.Materials, error) {
	panic("Bot discussion tools must not write shared Handoff materials")
}

func TestBotDiscussionToolsCanBeGrantedIndependently(t *testing.T) {
	ctx := t.Context()
	service, runtime, _ := newBotTest(t)
	service.Materials = botFixtureMaterials{}
	allowShared := false
	definition, err := service.Save(ctx, "ws", bot.Definition{
		Name: "Discussion fixture", AgentTargetID: "local:codex", AllowReferences: true,
		AllowSharedMaterials: &allowShared,
	}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	call := bot.CallInput{ID: "reference-only", Prompt: "Inspect the supplied context", SourceSessionID: "a",
		References: []bot.Reference{{SessionID: "a", MessageID: "old-reply"}}}
	if _, err := service.Start(ctx, "ws", definition.ID, call); err != nil {
		t.Fatal(err)
	}
	prompt := receive(t, runtime.executed).Prompt
	receive(t, runtime.reports)
	if !strings.Contains(prompt, "Selected fact: 17 mm") || strings.Contains(prompt, "Handoff decision marker") {
		t.Fatalf("reference-only Bot got the wrong discussion context: %q", prompt)
	}
	allowShared = true
	definition.AllowReferences, definition.AllowSharedMaterials = false, &allowShared
	definition, err = service.Save(ctx, "ws", definition, definition.Revision, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	call.ID = "forbidden-reference"
	if _, err := service.Start(ctx, "ws", definition.ID, call); !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("shared-materials-only Bot accepted a message reference: %v", err)
	}
	call.ID, call.References = "shared-materials-only", nil
	if _, err := service.Start(ctx, "ws", definition.ID, call); err != nil {
		t.Fatal(err)
	}
	prompt = receive(t, runtime.executed).Prompt
	receive(t, runtime.reports)
	if !strings.Contains(prompt, "Handoff decision marker") || strings.Contains(prompt, "Selected fact: 17 mm") {
		t.Fatalf("shared-materials-only Bot got the wrong discussion context: %q", prompt)
	}
}

func TestBotClaudeImportPreservesRuntimeAndCannotGrantWrite(t *testing.T) {
	service, _, _ := newBotTest(t)
	ctx := t.Context()
	importFiles := map[string]string{
		"bot.json": `{"name":"Architecture","agent":"claude","model":"sonnet","reasoningEffort":"low"}`,
		"SOUL.md":  "Review the architecture.",
	}
	def, err := service.Save(ctx, "ws", bot.Definition{}, 0, "", importFiles)
	if err != nil || def.AgentTargetID != "local:claude-code" || def.Model != "sonnet" ||
		def.ReasoningEffort != "low" || def.Permission != "read-only" {
		t.Fatalf("Claude Orca import = %+v, %v", def, err)
	}
	def.Permission = "workspace-write"
	if _, err := service.Save(ctx, "ws", def, def.Revision, "", nil); !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("Claude write ceiling edit = %v, want invalid", err)
	}
	list, err := service.List(ctx)
	if err != nil || len(list) != 1 || list[0].Revision != 1 || list[0].Permission != "read-only" {
		t.Fatalf("rejected edit changed the stored definition: %+v, %v", list, err)
	}
	substitute, err := service.Save(ctx, "ws",
		bot.Definition{Name: "Replacement", AgentTargetID: "local:codex"}, 0, "", importFiles)
	if err != nil || substitute.Model != "" || substitute.ReasoningEffort != "" || substitute.Instructions != def.Instructions {
		t.Fatalf("Orca replacement did not keep only portable settings: %+v, %v", substitute, err)
	}
}

func TestBotOrcaLaunchImportsModernChoicesWithoutGrantingPermission(t *testing.T) {
	service, _, _ := newBotTest(t)
	files := map[string]string{
		"bot.json": `{"name":"Imported","agent":"codex","model":"old-model","reasoningEffort":"old-effort","launch":{"model":"gpt-5.4","options":{"effort":"medium","fastMode":"true"}},"permissionMode":"full-access"}`,
	}
	def, err := service.Save(t.Context(), "ws", bot.Definition{}, 0, "", files)
	if err != nil || def.Model != "gpt-5.4" || def.ReasoningEffort != "medium" || def.Permission != "read-only" {
		t.Fatalf("modern Orca choices did not take priority or granted permission: %+v, %v", def, err)
	}
	encoded, err := json.Marshal(def)
	if err != nil || !strings.Contains(string(encoded), `"speed":"fast"`) {
		t.Fatalf("Orca fast mode was not stored as the Tutti speed tier: %s, %v", encoded, err)
	}
}

func TestBotTuttiAgentRequiresExplicitFullAccessAtDefinitionAndCall(t *testing.T) {
	service, agent, _ := newBotTest(t)
	ctx := t.Context()
	def, err := service.Save(ctx, "ws", bot.Definition{
		Name: "File reviewer", AgentTargetID: "local:tutti-agent", Permission: "full-access",
	}, 0, "", nil)
	if err != nil {
		t.Fatalf("save explicitly authorized Tutti Agent Bot: %v", err)
	}
	imported, err := service.Save(ctx, "ws", bot.Definition{}, 0, "", map[string]string{
		"bot.json": `{"name":"Imported review","agent":"tutti-agent","permission":"full-access"}`,
	})
	if err != nil || imported.Permission != "read-only" {
		t.Fatalf("legacy import obtained full access: %+v, %v", imported, err)
	}
	input := bot.CallInput{ID: "legacy", Prompt: "Only read this test file"}
	call, err := service.Start(ctx, "ws", def.ID, input)
	if err != nil || call.ID != input.ID {
		t.Fatalf("old client could not start the supported read-only call: %+v, %v", call, err)
	}
	if execution := receive(t, agent.executed); execution.Permission != "read-only" {
		t.Fatalf("old call inherited %q permission from the definition", execution.Permission)
	}
}

func TestBotClaudeFullAccessRequiresLiveSourceAndSeparatesReadOnlyHistory(t *testing.T) {
	service, agent, _ := newBotTest(t)
	ctx := t.Context()
	def, err := service.Save(ctx, "ws", bot.Definition{
		Name: "Scoped Claude", AgentTargetID: "local:claude-code", Permission: "full-access",
	}, 0, "", nil)
	if err != nil {
		t.Fatalf("save explicitly authorized Claude Bot: %v", err)
	}
	full := bot.CallInput{ID: "full", SourceSessionID: "a-full", Prompt: "Read this explicitly named fixture", Permission: "full-access"}
	restricted := full
	restricted.SourceSessionID = "a"
	if _, err := service.Start(ctx, "ws", def.ID, restricted); !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("source scope without full access accepted: %v", err)
	}
	if _, err := service.Start(ctx, "ws", def.ID, full); err != nil {
		t.Fatal(err)
	}
	fullRun := receive(t, agent.executed)
	if settled := receive(t, agent.reports); settled.Status != "completed" {
		t.Fatalf("full access call did not settle: %+v", settled)
	}
	if _, err := service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "read", SourceSessionID: "a", Prompt: "Check again"}); err != nil {
		t.Fatal(err)
	}
	readRun := receive(t, agent.executed)
	if fullRun.Permission != "full-access" || readRun.Permission != "read-only" ||
		fullRun.Call.TargetSessionID == readRun.Call.TargetSessionID {
		t.Fatalf("permissions/history not separated: full %+v, read %+v", fullRun.Call, readRun.Call)
	}
}

func TestBotContinuationOccursOnceAfterASuccessfulCall(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex"}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ ID, Prompt, Status string }{
		{"failed", "runtime failure", "failed"},
		{"canceled", "wait for cancellation", "canceled"},
		{"success", "review this", "completed"},
	} {
		input := bot.CallInput{ID: tc.ID, Prompt: tc.Prompt, SourceSessionID: "a", Continuation: "Apply the confirmed edit"}
		if _, err := service.Start(ctx, "ws", def.ID, input); err != nil {
			t.Fatal(err)
		}
		_ = receive(t, agent.executed)
		if tc.ID == "canceled" {
			if _, err := service.Cancel(ctx, "ws", def.ID, tc.ID); err != nil {
				t.Fatal(err)
			}
		}
		settled := receive(t, agent.reports)
		if settled.Status != tc.Status {
			t.Fatalf("settled %#v", settled)
		}
		if tc.ID == "success" {
			continued := receive(t, agent.continued)
			if continued.ID != tc.ID || continued.Result == "" {
				t.Fatalf("continuation %#v", continued)
			}
			if confirmed := receive(t, agent.reports); confirmed.ContinuationStatus != "submitted" {
				t.Fatalf("continuation status %#v", confirmed)
			}
		}
		if _, err := service.Start(ctx, "ws", def.ID, input); err != nil {
			t.Fatal(err)
		}
	}
	if len(agent.continued) != 0 || len(agent.executed) != 0 {
		t.Fatal("non-success or retry caused an extra execution")
	}
}

func TestBotExperiencePersistsWithoutAnExternalServiceAndHermesUsesExactScope(t *testing.T) {
	ctx := context.Background()
	service, agent, path := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex", Instructions: "Original", HermesMemory: true}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	input := bot.CallInput{ID: "correction", SourceSessionID: "a", Prompt: "Correction: the humidity threshold is 40%"}
	if _, err := service.Start(ctx, "ws", def.ID, input); err != nil {
		t.Fatal(err)
	}
	_ = receive(t, agent.executed)
	_ = receive(t, agent.reports)
	notes, unavailable, home, err := service.ListExperience(ctx, "ws", def.ID, "b", "humidity")
	if err != nil || len(notes) != 1 || notes[0].State != "candidate" || len(unavailable) != 1 {
		t.Fatalf("experience = %#v, %v, %v", notes, unavailable, err)
	}

	for range 2 {
		note, err := service.ChangeExperience(ctx, "ws", def.ID, "a", notes[0].ID, "support", "measurement run 7")
		if err != nil || len(note.Support) != 1 || note.State != "verified" {
			t.Fatalf("verify = %#v, %v", note, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, "memories"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "memories", "MEMORY.md"), []byte("humidity GROUP_AB_MEMORY"), 0o600); err != nil {
		t.Fatal(err)
	}
	notes, unavailable, _, err = service.ListExperience(ctx, "ws", def.ID, "b", "humidity")
	if err != nil || len(notes) != 2 || len(unavailable) != 0 || notes[1].State != "candidate" {
		t.Fatalf("Hermes = %#v, %v, %v", notes, unavailable, err)
	}
	for _, source := range []string{"c", ""} {
		other, _, otherHome, err := service.ListExperience(ctx, "ws", def.ID, source, "humidity")
		if err != nil || len(other) != 0 || otherHome == home {
			t.Fatalf("scope %q leaked %#v or %s: %v", source, other, otherHome, err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("memory:\n  provider: honcho\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	notes, unavailable, _, err = service.ListExperience(ctx, "ws", def.ID, "a", "humidity")
	if err != nil || len(notes) != 1 || len(unavailable) != 1 {
		t.Fatalf("external provider was accepted: %#v %v %v", notes, unavailable, err)
	}

	service.Close()
	reopened, err := workspacedata.OpenSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted := New(ctx, reopened, agent)
	defer restarted.Close()
	stored, err := restarted.List(ctx)
	if err != nil || len(stored) != 1 || stored[0].Instructions != "Original" {
		t.Fatalf("definition %#v %v", stored, err)
	}
	notes, _, _, err = restarted.ListExperience(ctx, "ws", def.ID, "b", "humidity")
	if err != nil || len(notes) != 1 || notes[0].State != "verified" {
		t.Fatalf("restarted %#v %v", notes, err)
	}
	withdrawn, err := restarted.ChangeExperience(ctx, "ws", def.ID, "a", notes[0].ID, "withdraw", "")
	if err != nil || withdrawn.State != "withdrawn" {
		t.Fatalf("withdraw %#v %v", withdrawn, err)
	}
}

func TestBotChineseExperienceRecalledInSearchAndPrompt(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex", HermesMemory: true}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "local-zh", SourceSessionID: "a", Prompt: "纠正：湿度阈值是40%"})
	if err != nil {
		t.Fatal(err)
	}
	_ = receive(t, agent.executed)
	_ = receive(t, agent.reports)
	notes, _, home, err := service.ListExperience(ctx, "ws", def.ID, "a", "")
	if err != nil || len(notes) != 1 {
		t.Fatalf("seed experience: %#v %v", notes, err)
	}
	if _, err := service.ChangeExperience(ctx, "ws", def.ID, "a", notes[0].ID, "support", "independent measurement"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "memories"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "memories", "MEMORY.md"), []byte("湿度阈值使用校准记录"), 0o600); err != nil {
		t.Fatal(err)
	}
	query := "请检查湿度阈值是否合理"
	notes, unavailable, _, err := service.ListExperience(ctx, "ws", def.ID, "b", query)
	if err != nil || len(notes) != 2 || len(unavailable) != 0 {
		t.Fatalf("Chinese search = %#v, unavailable %v, error %v", notes, unavailable, err)
	}
	for _, source := range []string{"b", "c"} {
		_, err := service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "review-" + source, SourceSessionID: source, Prompt: query})
		if err != nil {
			t.Fatal(err)
		}
		got := receive(t, agent.executed).Prompt
		for _, evidence := range []string{"湿度阈值是40%", "湿度阈值使用校准记录"} {
			if strings.Contains(got, evidence) != (source == "b") {
				t.Errorf("source %s prompt = %s", source, got)
			}
		}
		_ = receive(t, agent.reports)
	}
}

type countingBotStore struct {
	Store
	mutations int
}

func (s *countingBotStore) MutateBotState(ctx context.Context, id string, mutate func(*bot.State) error) error {
	s.mutations++
	return s.Store.MutateBotState(ctx, id, mutate)
}

func TestBotRecoverOnlySettlesInterruptedCalls(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex"}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Store.MutateBotState(ctx, def.ID, func(state *bot.State) error {
		for _, call := range []bot.Call{
			{ID: "old", Status: "completed"},
			{ID: "old-canceled", Status: "canceled"},
			{ID: "running", Status: "running"},
			{ID: "continuation", Status: "completed", ContinuationStatus: "pending"},
		} {
			call.BotID, call.SourceSessionID = def.ID, "a"
			state.Calls = append(state.Calls, bot.CallRecord{Call: call, Scope: bot.Scope{WorkspaceID: "ws"}})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store := &countingBotStore{Store: service.Store}
	service.Store = store
	if err := service.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	settled := receive(t, agent.reports)
	continued := receive(t, agent.reports)
	if settled.ID != "running" || settled.Status != "failed" || continued.ID != "continuation" || continued.ContinuationStatus != "interrupted" || len(agent.reports) != 0 {
		t.Errorf("unexpected recovery reports: %#v %#v, extra=%d", settled, continued, len(agent.reports))
	}
	store.mutations = 0
	if err := service.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if store.mutations != 0 || len(agent.reports) != 0 || len(agent.continued) != 0 {
		t.Errorf("repeat recovery: writes=%d reports=%d continues=%d", store.mutations, len(agent.reports), len(agent.continued))
	}
}

func TestBotRunningReportAndSourceCancellation(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex"}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	call, err := service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "cancel-from-source", SourceSessionID: "a", Prompt: "wait for cancellation"})
	if err != nil {
		t.Fatal(err)
	}
	_ = receive(t, agent.executed)
	running := receive(t, agent.progress)
	if running.ID != call.ID || running.SourceSessionID != "a" || running.Status != "running" {
		t.Fatalf("wrong running projection: %#v", running)
	}
	canceled, err := service.Cancel(ctx, "ws", def.ID, call.ID)
	if err != nil || canceled.Status != "canceled" {
		t.Fatalf("cancel = %#v %v", canceled, err)
	}
	settled := receive(t, agent.reports)
	if settled.ID != running.ID || settled.SourceSessionID != running.SourceSessionID || settled.Status != "canceled" || len(agent.continued) != 0 {
		t.Fatalf("wrong cancellation projection: %#v", settled)
	}
}

type failingBotReportAgent struct {
	testAgent
}

func (failingBotReportAgent) Report(context.Context, bot.CallRecord) error {
	return errors.New("timeline temporarily unavailable")
}

func TestBotRecoverRetriesUnacknowledgedTerminalReport(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex"}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	service.Agent = failingBotReportAgent{agent}
	if _, err := service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "completed-without-report", SourceSessionID: "a", Prompt: "review"}); err != nil {
		t.Fatal(err)
	}
	_ = receive(t, agent.executed)
	// Finish finalization before simulating a restart between the failed
	// projection and its acknowledgement.
	service.work.Wait()
	service.Close()
	restarted := New(ctx, service.Store, agent)
	defer restarted.Close()
	if err := restarted.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	report := receive(t, agent.reports)
	if report.ID != "completed-without-report" || report.Status != "completed" || report.Result == "" {
		t.Fatalf("pending result was lost: %#v", report)
	}
	if err := restarted.Recover(ctx); err != nil || len(agent.reports) != 0 || len(agent.executed) != 0 {
		t.Fatalf("acknowledged result repeated: %v", err)
	}
}
