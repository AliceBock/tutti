package workspace

import (
	"testing"

	workspacefiles "github.com/tutti-os/tutti/packages/workspace/files"
)

func TestGeneratedFileSearchResponseCarriesChangedPaths(t *testing.T) {
	t.Parallel()

	response := GeneratedFileSearchResponseFromDomain(workspacefiles.SearchResult{
		WorkspaceID:  "ws-1",
		Root:         "/workspace",
		Entries:      []workspacefiles.SearchEntry{},
		ChangedPaths: []string{"/workspace/docs/specs/plan.md"},
	})
	if response.ChangedPaths == nil || len(*response.ChangedPaths) != 1 ||
		(*response.ChangedPaths)[0] != "/workspace/docs/specs/plan.md" {
		t.Fatalf("changedPaths = %#v", response.ChangedPaths)
	}

	without := GeneratedFileSearchResponseFromDomain(workspacefiles.SearchResult{
		WorkspaceID: "ws-1",
		Root:        "/workspace",
		Entries:     []workspacefiles.SearchEntry{},
	})
	if without.ChangedPaths != nil {
		t.Fatalf("changedPaths without request = %#v", without.ChangedPaths)
	}
}
