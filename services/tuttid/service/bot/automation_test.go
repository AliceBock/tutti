package bot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	workspacedata "github.com/tutti-os/tutti/services/tuttid/data/workspace"
)

func TestBotAutomationRejectsUnavailableTargetAndSuspendsRevokedAuthority(t *testing.T) {
	service, agent, _ := newBotTest(t)
	ctx := t.Context()
	var restricted atomic.Bool
	var unavailable atomic.Bool
	agent.authority = func() bool { return !restricted.Load() }
	agent.targetUnavailable = unavailable.Load
	service.Agent = agent
	def, err := service.Save(ctx, "ws", bot.Definition{
		Name: "Files", AgentTargetID: "local:codex", Permission: "full-access",
	}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	rule := bot.Trigger{Enabled: true, Kind: "interval", EveryMinutes: 1, Prompt: "Read selected files", SourceSessionID: "a-full", AllowFullAccess: true}
	unavailable.Store(true)
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, rule); !errors.Is(err, bot.ErrInvalid) {
		t.Errorf("enabled rule accepted with unavailable runtime: %v", err)
	}
	unavailable.Store(false)
	saved, err := service.SaveTrigger(ctx, "ws", def.ID, rule)
	if err != nil {
		t.Fatal(err)
	}
	service.dispatchTriggers(ctx, *saved.NextAt, "", "", "")
	if run := receive(t, agent.executed); run.Permission != "full-access" {
		t.Fatalf("explicit rule grant used %q", run.Permission)
	}
	if report := receive(t, agent.reports); report.Status != "completed" {
		t.Fatalf("authorized rule completed as %q", report.Status)
	}
	restricted.Store(true)
	service.dispatchTriggers(ctx, time.Now().Add(2*time.Minute), "", "", "")
	rules, err := service.ListTriggers(ctx, "ws", def.ID)
	if err != nil || len(rules) != 1 || rules[0].Enabled || rules[0].NextAt != nil ||
		rules[0].AllowFullAccess || rules[0].SuspensionReason != "configuration-invalid" {
		t.Fatalf("revoked rule was not suspended: %+v, %v", rules, err)
	}
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, saved); !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("revoked grant could be re-enabled: %v", err)
	}
	restricted.Store(false)
	service.dispatchTriggers(ctx, time.Now().Add(3*time.Minute), "", "", "")
	if len(agent.executed) != 0 {
		t.Fatal("suspended rule resumed without user authorization")
	}
}

func TestBotAutomationDowngradeRevokesRuleGrantAcrossDispatch(t *testing.T) {
	service, agent, _ := newBotTest(t)
	ctx := t.Context()
	def, err := service.Save(ctx, "ws", bot.Definition{
		Name: "Files", AgentTargetID: "local:codex", Permission: "full-access",
	}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	rule, err := service.SaveTrigger(ctx, "ws", def.ID, bot.Trigger{
		Kind: "turn-completed", Enabled: true, AllowFullAccess: true,
		Prompt: "Read selected files", SourceSessionID: "a-full",
	})
	if err != nil {
		t.Fatal(err)
	}
	def.Permission = "read-only"
	if _, err := service.Save(ctx, "ws", def, def.Revision, "", nil); err != nil {
		t.Fatal(err)
	}
	rules, err := service.ListTriggers(ctx, "ws", def.ID)
	if err != nil || len(rules) != 1 || rules[0].Enabled || rules[0].AllowFullAccess ||
		rules[0].SuspensionReason != "bot-changed" {
		t.Fatalf("changed Bot left a live rule grant: %+v, %v", rules, err)
	}
	service.dispatchTriggers(ctx, time.Now(), "ws", rule.SourceSessionID, "turn-1")
	if len(agent.executed) != 0 {
		t.Fatal("disabled rule executed after the definition was downgraded")
	}
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, rule); !errors.Is(err, bot.ErrInvalid) {
		t.Fatalf("previous grant could be enabled: %v", err)
	}
	rule.AllowFullAccess = false
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, rule); err != nil {
		t.Fatal(err)
	}
	service.dispatchTriggers(ctx, time.Now(), "ws", rule.SourceSessionID, "turn-2")
	if call := receive(t, agent.executed); call.Permission != "read-only" {
		t.Fatalf("explicitly restored rule used %q", call.Permission)
	}
}

func TestBotTriggersStayDisabledAcrossRestartAndDeletion(t *testing.T) {
	ctx := context.Background()
	service, agent, path := newBotTest(t)
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Automation", AgentTargetID: "local:codex"}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	interval, err := service.SaveTrigger(ctx, "ws", def.ID, bot.Trigger{
		Kind: "interval", EveryMinutes: 1, Prompt: "scheduled",
	})
	if err != nil {
		t.Fatal(err)
	}
	event, err := service.SaveTrigger(ctx, "ws", def.ID, bot.Trigger{
		Kind: "turn-completed", SourceSessionID: "a", Prompt: "event",
	})
	if err != nil {
		t.Fatal(err)
	}
	service.dispatchTriggers(ctx, time.Now().Add(time.Minute), "", "", "")
	service.dispatchTriggers(ctx, time.Now(), "ws", "a", "turn-1")
	if len(agent.executed) != 0 {
		t.Fatal("new disabled trigger executed")
	}
	interval.Enabled, event.Enabled = true, true
	interval, err = service.SaveTrigger(ctx, "ws", def.ID, interval)
	if err != nil {
		t.Fatal(err)
	}
	event, err = service.SaveTrigger(ctx, "ws", def.ID, event)
	if err != nil {
		t.Fatal(err)
	}
	service.dispatchTriggers(ctx, *interval.NextAt, "", "", "")
	service.dispatchTriggers(ctx, time.Now(), "ws", "a", "turn-1")
	observed := map[string]bool{}
	for range 2 {
		execution := receive(t, agent.executed)
		observed[execution.Call.Prompt] = true
		if execution.Permission != "read-only" || execution.Call.Input.Continuation != "" {
			t.Fatalf("trigger authority %#v", execution)
		}
	}
	if !observed["event"] || !observed["scheduled"] {
		t.Fatalf("trigger outputs %#v", observed)
	}
	_ = receive(t, agent.reports)
	deadline := time.Now().Add(5 * time.Second)
	for {
		calls, err := service.ListCalls(ctx, "ws", def.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(calls) == 1 && calls[0].Status == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("scheduled run did not settle")
		}
		time.Sleep(5 * time.Millisecond)
	}
	service.dispatchTriggers(ctx, time.Now(), "ws", "a", "turn-1")
	interval.Enabled, interval.NextAt, event.Enabled = false, nil, false
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, interval); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveTrigger(ctx, "ws", def.ID, event); err != nil {
		t.Fatal(err)
	}
	service.Close()
	reopened, err := workspacedata.OpenSQLiteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted := New(ctx, reopened, agent)
	defer restarted.Close()
	restarted.dispatchTriggers(ctx, time.Now().Add(24*time.Hour), "", "", "")
	restarted.dispatchTriggers(ctx, time.Now(), "ws", "a", "turn-2")
	if len(agent.executed) != 0 {
		t.Fatal("duplicate delivery or disabled trigger executed")
	}
	if err := restarted.Delete(ctx, def.ID); err != nil {
		t.Fatal(err)
	}
	restarted.dispatchTriggers(ctx, time.Now().Add(48*time.Hour), "", "", "")
	restarted.dispatchTriggers(ctx, time.Now(), "ws", "a", "turn-3")
	definitions, err := restarted.List(ctx)
	if err != nil || len(definitions) != 0 || len(agent.executed) != 0 {
		t.Fatalf("deletion left trigger state: %#v %v", definitions, err)
	}
}

func TestPersonalAgentRepeatedQueriesDoNotVerifyAndDisconnectKeepsLocalExperience(t *testing.T) {
	ctx := context.Background()
	service, agent, _ := newBotTest(t)
	export := filepath.Join(t.TempDir(), "personal-agent.json")
	record := map[string]any{"id": "source", "revision": "1", "scope": bot.Scope{WorkspaceID: "ws", Kind: "handoff", ID: "group-ab"},
		"text": "humidity external evidence", "support": []string{"source check"}}
	data, err := json.Marshal(map[string]any{"version": 1, "records": []any{record, record}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(export, data, 0o600); err != nil {
		t.Fatal(err)
	}
	def, err := service.Save(ctx, "ws", bot.Definition{Name: "Reviewer", AgentTargetID: "local:codex", PersonalAgentFile: export}, 0, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, "ws", def.ID, bot.CallInput{ID: "local", SourceSessionID: "a", Prompt: "Correction: humidity local record"}); err != nil {
		t.Fatal(err)
	}
	_ = receive(t, agent.executed)
	_ = receive(t, agent.reports)
	for range 2 {
		notes, missing, _, err := service.ListExperience(ctx, "ws", def.ID, "b", "humidity")
		if err != nil || len(missing) != 0 || len(notes) != 2 || notes[1].State != "candidate" || len(notes[1].Support) != 1 {
			t.Fatalf("external lookup %#v %v %v", notes, missing, err)
		}
	}
	if err := os.Remove(export); err != nil {
		t.Fatal(err)
	}
	notes, missing, _, err := service.ListExperience(ctx, "ws", def.ID, "a", "humidity")
	if err != nil || len(missing) != 1 || missing[0] != "PersonalAgent" || len(notes) != 1 || notes[0].Source != "correction:local" {
		t.Fatalf("disconnect %#v %v %v", notes, missing, err)
	}
}
