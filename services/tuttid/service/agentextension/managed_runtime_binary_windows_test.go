package agentextension

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentTargetSetupRejectsManagedBinaryWithoutNoFollow(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	binary := managedBinaryFixtureBytes(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unsupported Windows install requested %s", r.URL.Path)
		http.NotFound(w, r)
	}))
	defer server.Close()
	service, targetID := setupBinaryFixture(t, server, binary, true, &probeTransport{})
	input := InstallPlanInput{WorkspaceID: "workspace-1", AgentTargetID: targetID}
	plan, err := service.Plans.GetInstallPlan(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Install(context.Background(), InstallInput{
		WorkspaceID: input.WorkspaceID, AgentTargetID: targetID,
		PlanDigest: plan.PlanDigest, ClientActionID: "windows-unsupported-binary",
	}); err != nil {
		t.Fatal(err)
	}
	failed := waitForSetupStatus(t, service, targetID, SetupFailed)
	if failed.Action == nil || failed.Action.ErrorCode != "install_failed" ||
		!strings.Contains(failed.Action.ErrorMessage, "no-follow managed binary runtime activation is unavailable") {
		t.Fatalf("Windows binary installation failure = %#v", failed.Action)
	}
	assertPathDoesNotExist(t, plan.InstallRoot)
	assertPathDoesNotExist(t, filepath.Join(service.Plans.Manager.RuntimeBinDir, "grok.cmd"))
}
