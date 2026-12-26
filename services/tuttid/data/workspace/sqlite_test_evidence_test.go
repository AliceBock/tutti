package workspace

import (
	"testing"

	"github.com/tutti-os/tutti/services/tuttid/biz/testevidence"
)

func TestEvidenceConcurrentReportsPreserveFirstFailure(t *testing.T) {
	ctx := t.Context()
	store := openTestSQLiteStore(t)
	seedTerminalAnalyticsWorkspace(t, store, "ws")
	failed := testevidence.Record{CaseID: "install", Result: "fail", SourceSessionID: "one"}
	if ok, err := store.SaveTestEvidence(ctx, "ws", "project", failed); err != nil || !ok {
		t.Fatal(ok, err)
	}
	late := testevidence.Record{CaseID: "install", Result: "pass", SourceSessionID: "two"}
	if ok, err := store.SaveTestEvidence(ctx, "ws", "project", late); err != nil || ok {
		t.Fatalf("late success saved=%v, err=%v", ok, err)
	}
	got, err := store.ListTestEvidence(ctx, "ws", "project", "install")
	if err != nil || len(got) != 1 || got[0].SourceSessionID != "one" || got[0].Result != "fail" {
		t.Fatalf("lost failure: %#v %v", got, err)
	}
}
