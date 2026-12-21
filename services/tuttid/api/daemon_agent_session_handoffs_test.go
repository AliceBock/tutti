package api

import (
	"context"
	"testing"

	generated "github.com/tutti-os/tutti/services/tuttid/api/generated"
	workspace "github.com/tutti-os/tutti/services/tuttid/biz/workspace"
)

type groupListStore struct{ AgentSessionHandoffStore }

func (groupListStore) ListAgentSessionHandoffDestinations(_ context.Context, workspaceID, sourceID string, includeSource bool) ([]workspace.AgentHandoffDestination, error) {
	members := []workspace.AgentHandoffDestination{{SessionID: "child", SourceSessionID: sourceID}}
	if includeSource {
		members = append(members, workspace.AgentHandoffDestination{SessionID: sourceID})
	}
	return members, nil
}

func TestHandoffGroupNavigationIncludesSourceOnlyOnRequest(t *testing.T) {
	api := DaemonAPI{AgentSessionHandoffs: groupListStore{}}
	req := generated.ListAgentSessionHandoffDestinationsRequestObject{WorkspaceID: "ws", AgentSessionID: "root"}
	for _, want := range []int{1, 2} {
		result, err := api.ListAgentSessionHandoffDestinations(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		rows, ok := result.(generated.ListAgentSessionHandoffDestinations200JSONResponse)
		if !ok || len(rows) != want || rows[0].SourceSessionId == nil || *rows[0].SourceSessionId != "root" {
			t.Fatalf("unexpected group %#v", result)
		}
		if want == 2 && (rows[1].SourceSessionId != nil || rows[1].AgentSessionId != "root") {
			t.Fatalf("unexpected root %#v", rows[1])
		}
		include := true
		req.Params.IncludeSource = &include
	}
}
