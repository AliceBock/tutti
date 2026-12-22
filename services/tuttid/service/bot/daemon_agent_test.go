package bot

import (
	"context"
	"errors"
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/biz/agenttarget"
	"github.com/tutti-os/tutti/services/tuttid/biz/bot"
	"github.com/tutti-os/tutti/services/tuttid/service/agent"
)

func TestACPBotImportAndCallRequireSeparateFullAccess(t *testing.T) {
	for _, key := range []string{"antigravity", "qoder", "dsh", "hermes"} {
		t.Run(key, func(t *testing.T) {
			service, executor, _ := newBotTest(t)
			ref, err := agenttarget.CanonicalLaunchRefJSON("acp:"+key, agenttarget.LaunchRef{
				Type: agenttarget.LaunchRefTypeAgentExtension, ExtensionInstallationID: key + "@isolated-test",
			})
			if err != nil {
				t.Fatal(err)
			}
			target := agenttarget.Target{
				ID: "extension:" + key, Provider: "acp:" + key, Name: key, Source: agenttarget.SourceSystem,
				Enabled: true, AvailabilityStatus: "ready", LaunchRefJSON: ref,
			}
			service.Agent = botTestCatalogExecutor{testAgent: executor, catalog: DaemonAgent{Targets: botTestTargetCatalog{target}}}
			files := map[string]string{"bot.json": `{"name":"Review fixtures","agent":"` + key + `","permission":"full-access"}`}
			ctx := t.Context()
			if _, err := service.Save(ctx, "ws", bot.Definition{}, 0, "", files); !errors.Is(err, bot.ErrFullAccessConfirmation) {
				t.Fatalf("import inherited permission from Orca content: %v", err)
			}
			saved, err := service.Save(ctx, "ws", bot.Definition{Permission: "full-access"}, 0, "", files)
			if err != nil || saved.AgentTargetID != target.ID {
				t.Fatalf("save authorized extension definition: %+v, %v", saved, err)
			}
			request := bot.CallInput{ID: "fixture-call", Prompt: "Review the fixture"}
			if _, err := service.Start(ctx, "ws", saved.ID, request); !errors.Is(err, bot.ErrFullAccessConfirmation) {
				t.Fatalf("legacy call inherited the Bot's permission: %v", err)
			}
			request.Permission = "full-access"
			if _, err := service.Start(ctx, "ws", saved.ID, request); err != nil {
				t.Fatal(err)
			}
			if execution := receive(t, executor.executed); execution.Target.Provider != target.Provider ||
				execution.Permission != "full-access" || execution.Call.Scope.Kind != "independent" {
				t.Fatalf("confirmed call dispatched unexpected authority or runtime: %+v", execution)
			}
		})
	}
}

type botTestCatalogExecutor struct {
	testAgent
	catalog DaemonAgent
}

func (a botTestCatalogExecutor) ResolveTarget(ctx context.Context, ws, id string) (Target, error) {
	return a.catalog.ResolveTarget(ctx, ws, id)
}

func TestBotResolvesInstalledExtensionWithItsOwnRuntime(t *testing.T) {
	for _, key := range []string{"antigravity", "qoder", "dsh", "hermes"} {
		t.Run(key, func(t *testing.T) {
			provider := "acp:" + key
			ref, err := agenttarget.CanonicalLaunchRefJSON(provider, agenttarget.LaunchRef{
				Type: agenttarget.LaunchRefTypeAgentExtension, ExtensionInstallationID: key + "@isolated-test",
			})
			if err != nil {
				t.Fatal(err)
			}
			harness := agenttarget.Target{
				ID: "extension:" + key, Provider: provider, Name: key, Source: agenttarget.SourceSystem,
				Enabled: true, AvailabilityStatus: "available", LaunchRefJSON: ref,
			}
			a := DaemonAgent{Targets: botTestTargetCatalog{harness}}
			resolved, err := a.ResolveTarget(context.Background(), "ws", harness.ID)
			if err != nil {
				t.Fatalf("resolve installed %s: %v", key, err)
			}
			if resolved.Provider != provider || resolved.HarnessID != harness.ID || resolved.LaunchRef != ref {
				t.Fatalf("resolved a different runtime: %+v", resolved)
			}
			a.Targets = botTestTargetCatalog{{
				ID: harness.ID, Provider: provider, Name: key, Source: agenttarget.SourceSystem,
				Enabled: true, AvailabilityStatus: "not_installed", LaunchRefJSON: ref,
			}}
			if _, err := a.ResolveTarget(context.Background(), "ws", harness.ID); err == nil {
				t.Fatal("uninstalled extension can run")
			}
		})
	}
}

type botTestTargetCatalog []agenttarget.Target

func (targets botTestTargetCatalog) List(context.Context) ([]agenttarget.Target, error) {
	return targets, nil
}

func TestPlanningSourceCannotAuthorizeBotWrites(t *testing.T) {
	project := t.TempDir()
	session := agent.Session{
		ID: "planning", Provider: "codex",
		Cwd: project, RailSectionKind: "project", RailProjectPath: project,
		Settings: &agent.ComposerSettings{PermissionModeID: "full-access", PlanMode: true},
	}
	authority := botSourceAuthority(session)
	if authority.ProjectDirectory != "" || authority.FullAccess {
		t.Fatalf("planning source granted mutation authority: %+v", authority)
	}
}
