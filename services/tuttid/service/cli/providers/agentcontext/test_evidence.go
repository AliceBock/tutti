package agentcontext

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"time"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/testevidence"
	agentservice "github.com/tutti-os/tutti/services/tuttid/service/agent"
	cliservice "github.com/tutti-os/tutti/services/tuttid/service/cli"
	"github.com/tutti-os/tutti/services/tuttid/service/cli/framework"
)

type TestEvidenceStore interface {
	GetSession(context.Context, string, string) (agentstore.Session, bool, error)
	ListTestEvidence(context.Context, string, string, string) ([]testevidence.Record, error)
	SaveTestEvidence(context.Context, string, string, testevidence.Record) (bool, error)
}

func (p Provider) WithTestEvidence(store TestEvidenceStore) Provider {
	p.testEvidence = store
	return p
}

type testEvidenceInput struct {
	CaseID      string `cli:"case-id" description:"Stable test identifier including its selector."`
	Inputs      string `cli:"inputs" description:"Runner SHA-256 of complete test, code and configuration inputs."`
	Environment string `cli:"environment" description:"Runner SHA-256 of execution environment."`
}

type testRecordInput struct {
	CaseID      string `cli:"case-id" validate:"required"`
	Inputs      string `cli:"inputs" validate:"required" description:"Recomputed input SHA-256 after the test."`
	Environment string `cli:"environment" validate:"required" description:"Recomputed environment SHA-256 after the test."`
	Preflight   string `cli:"preflight" validate:"required" description:"Token from test-evidence before the run."`
	Result      string `cli:"result" validate:"required" enum:"pass,fail"`
	Evidence    string `cli:"evidence" validate:"required" description:"Short run reference only. Omit logs, credentials and absolute paths."`
}

func evidenceOutput(view framework.OutputView) framework.OutputSpec {
	return framework.OutputSpec{DefaultMode: cliservice.OutputModeJSON, DefaultView: view, JSON: true,
		JSONViews: map[framework.OutputView]func(any) map[string]any{view: func(value any) map[string]any { return value.(map[string]any) }}}
}

func (p Provider) newTestEvidenceCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[testEvidenceInput]{
		ID: appID + ".agent.test-evidence", Path: []string{"agent", "test-evidence"},
		Summary:     "Find recent Agent-reported test evidence in this project",
		Description: "List up to 20 latest cases or supply a case ID. Provide both runner fingerprints to check a candidate before testing. Always run final smoke checks.",
		Kind:        framework.KindGet,
		Workspace:   framework.WorkspaceRequired,
		Inputs:      framework.FromStruct[testEvidenceInput](),
		Output:      evidenceOutput(framework.ViewDetail),
		Run:         p.runTestEvidence,
	})
}

func (p Provider) newTestRecordCommand() cliservice.Command {
	return framework.Register(framework.CommandSpec[testRecordInput]{
		ID: appID + ".agent.test-record", Path: []string{"agent", "test-record"},
		Summary:     "Record an Agent-reported test result for this project",
		Description: "Report a completed test with its original preflight and independently recomputed fingerprints. Saves only the latest result per case.",
		Kind:        framework.KindAction,
		Workspace:   framework.WorkspaceRequired,
		Inputs:      framework.FromStruct[testRecordInput](),
		Output:      evidenceOutput(framework.ViewSummary),
		Run:         p.runTestRecord,
	})
}

var (
	fingerprintPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	casePattern        = regexp.MustCompile(`^[\p{L}0-9_][\p{L}0-9_ ./:@+#=,-]{0,255}$`)
	referencePattern   = regexp.MustCompile(`^[\p{L}0-9_][\p{L}0-9_./#:@+-]{0,159}$`)
)

type evidenceSnapshot struct {
	project   string
	head      string
	items     []testevidence.Record
	revision  int64
	preflight string
}

func validEvidenceQuery(input testEvidenceInput, writing bool) bool {
	if input.CaseID != "" && (!casePattern.MatchString(input.CaseID) ||
		strings.Contains(input.CaseID, "..") || strings.Contains(input.CaseID, ":/") || strings.Contains(input.CaseID, " /")) {
		return false
	}
	if input.Inputs == "" && input.Environment == "" && !writing {
		return true
	}
	return input.CaseID != "" && fingerprintPattern.MatchString(input.Inputs) && fingerprintPattern.MatchString(input.Environment)
}

func (p Provider) evidenceScope(ctx context.Context, invoke framework.InvokeContext, query testEvidenceInput, writing bool) (evidenceSnapshot, error) {
	for key := range invoke.Request.Input {
		switch key {
		case "case-id", "inputs", "environment":
		case "result", "preflight", "evidence":
			if !writing {
				return evidenceSnapshot{}, cliservice.InvalidInputKeyError(key)
			}
		default:
			return evidenceSnapshot{}, cliservice.InvalidInputKeyError(key)
		}
	}
	if !validEvidenceQuery(query, writing) {
		return evidenceSnapshot{}, cliservice.InvalidInputReasonError("invalid_test_evidence", "Use a case identifier and two complete SHA-256 fingerprints for a reuse check", nil)
	}
	if p.testEvidence == nil {
		return evidenceSnapshot{}, cliservice.ServiceUnavailableError("Test evidence unavailable", nil)
	}
	sessionID := invoke.Request.Context.AgentSessionID
	invalid := cliservice.InvalidInputReasonError("test_session_required", "Run inside an existing workspace session with an accessible project directory", nil)
	if strings.TrimSpace(sessionID) == "" || invoke.WorkspaceID == "" || invoke.Request.Context.WorkspaceID != invoke.WorkspaceID {
		return evidenceSnapshot{}, invalid
	}
	session, found, err := p.testEvidence.GetSession(ctx, invoke.WorkspaceID, sessionID)
	if err != nil {
		return evidenceSnapshot{}, cliservice.WorkspaceOperationError("Cannot resolve test session", err)
	}
	if !found {
		return evidenceSnapshot{}, invalid
	}
	project, head, err := agentservice.TestEvidenceProject(ctx, session.Cwd)
	if err != nil {
		return evidenceSnapshot{}, invalid
	}
	rows, err := p.testEvidence.ListTestEvidence(ctx, invoke.WorkspaceID, project, query.CaseID)
	if err != nil {
		return evidenceSnapshot{}, cliservice.WorkspaceOperationError("Cannot read test evidence", err)
	}
	snapshot := evidenceSnapshot{project: project, head: head, items: rows}
	if query.Inputs != "" {
		if len(rows) > 0 {
			snapshot.revision = rows[0].Revision
		}
		// Bind the before/after runner reports to one checkout snapshot and case
		// revision. This is a staleness check, not proof that the agent ran a test.
		fields := []string{invoke.WorkspaceID, project, sessionID, head, query.CaseID, query.Inputs, query.Environment}
		snapshot.preflight = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q:%d", fields, snapshot.revision)))
	}
	return snapshot, nil
}

func (p Provider) runTestEvidence(ctx context.Context, invoke framework.InvokeContext, input testEvidenceInput) (any, error) {
	snapshot, err := p.evidenceScope(ctx, invoke, input, false)
	if err != nil {
		return nil, err
	}
	items := make([]any, 0, len(snapshot.items))
	for _, r := range snapshot.items {
		item := map[string]any{
			"caseId": r.CaseID, "result": r.Result, "evidence": r.Evidence,
			"sourceSessionId": r.SourceSessionID, "agentReported": true, "recordedAt": r.RecordedAt,
		}
		if input.CaseID != "" {
			item["head"] = r.Head
			item["inputs"] = r.Inputs
			item["environment"] = r.Environment
		}
		items = append(items, item)
	}
	reason := testevidence.MatchReason(snapshot.items, input.Inputs, input.Environment)
	scope := "repository"
	if snapshot.head == "" {
		scope = "directory"
	}
	return map[string]any{"scope": scope, "items": items, "reason": reason, "reusable": reason == "match", "preflight": snapshot.preflight}, nil
}

func (p Provider) runTestRecord(ctx context.Context, invoke framework.InvokeContext, input testRecordInput) (any, error) {
	if mode := invoke.Request.OutputMode; mode != "" && mode != cliservice.OutputModeJSON {
		return nil, cliservice.InvalidInputReasonError("test_record_json_required", "Use --json to record test evidence", nil)
	}
	if !referencePattern.MatchString(input.Evidence) || strings.Contains(input.Evidence, "..") || strings.Contains(input.Evidence, ":/") {
		return nil, cliservice.InvalidInputKeyError("evidence")
	}
	query := testEvidenceInput{CaseID: input.CaseID, Inputs: input.Inputs, Environment: input.Environment}
	snapshot, err := p.evidenceScope(ctx, invoke, query, true)
	if err != nil {
		return nil, err
	}
	stale := cliservice.InvalidInputReasonError("test_evidence_changed", "Preflight changed. Recheck evidence before retesting.", nil)
	if snapshot.preflight != input.Preflight {
		return nil, stale
	}
	item := testevidence.Record{
		CaseID: input.CaseID, Inputs: input.Inputs, Environment: input.Environment,
		Result: input.Result, Evidence: input.Evidence, SourceSessionID: invoke.Request.Context.AgentSessionID,
		Head: snapshot.head, Revision: snapshot.revision, RecordedAt: time.Now().UnixMilli(),
	}

	saved, err := p.testEvidence.SaveTestEvidence(ctx, invoke.WorkspaceID, snapshot.project, item)
	if err != nil {
		return nil, cliservice.WorkspaceOperationError("Cannot save test evidence", err)
	}
	if !saved {
		return nil, stale
	}
	return map[string]any{"recorded": true, "agentReported": true}, nil
}
