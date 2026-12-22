package bot

import (
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/service/agent"
)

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
