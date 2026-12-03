# Tutti × My Superpowers: Orchestrator, Goal-Loop & Worktree `@` Repair Spec (`R-01`–`R-10`)

## Problem Statement

An independent code review of the `tutti-dsh-windows` worktree against [2026-12-02-my-superpowers-orchestrator-loop-spec.md](2026-12-02-my-superpowers-orchestrator-loop-spec.md) found 2 Blockers (`R-01`, `R-02`), 5 Majors (`R-03`–`R-07`), 2 Minors (`R-08`, `R-09`), and 1 Nit (`R-10`) that prevent the Orchestrator UI, Goal-Loop recovery/security, and worktree-first `@` file mentions from working end-to-end in live sessions.

## Solution

Deliver a tightly scoped, single-executor repair pass in the existing `tutti-dsh-windows` worktree that resolves all 10 findings without expanding scope or altering `packages/agent/host/`:

1. **Fix Orchestrator UI Reactivity, Overrides, and Model Catalog (`R-01`, `R-02`, `R-05`, `R-08`)**: Fix the stale closure in `useTuttiModeOrchestrator.decide`, subscribe to live workflow/issue update events so the Loop Decision Gate renders automatically after a verdict, load `composer-options` whenever a role target is selected or hydrated, reset `model`/`reasoningEffort` whenever a role target changes, and surface distinct validation vs save vs loop-decision error messages.
2. **Harden Daemon Loop Recovery, Authorization, Target Fencing, and Cap Updates (`R-03`, `R-04`, `R-07`, `R-09`)**: Wire `RecoverRoleDispatches` into the execution worker sweep, enforce `source_session_id` authorization on CLI `loop-decision`, snapshot `ReviewTargetBinding` onto `GoalReview` at launch and reject stale verdict admissions, apply updated `maxRounds` on conflict, and make Orchestrator role configuration accessible before execution begins (in `review` phase) while clarifying/scoping `gateMode` and initial role wiring so no dead controls remain.
3. **Fix Worktree-First `@` Mention Scoping & Dirty-File Boosting (`R-06`)**: Run `git status` against `searchRootPath` (`within`) rather than workspace `rootPath`, enable worktree scoping and `includeChangedFiles` on empty `@` queries when `sessionCwd` is present, and stop widening nested worktree paths up to a parent registered `UserProject`.
4. **Fix Architecture Doc Formatting (`R-10`)**: Replace literal `\n` sequences in `docs/architecture/workspace-workflows.md`.

## User Stories

1. As a developer at the Loop Decision Gate, I want my selected per-step override `(agentTargetId, model, reasoningEffort)` to be submitted accurately when I click `Repair now` or `Decompose first`, so that mid-loop agent swapping actually takes effect (`R-01`).
2. As a developer watching an active execution in `TuttiWorkflowDock`, I want the Orchestrator panel to refresh automatically when `GoalReview` submits a verdict, so that the Loop Decision Gate appears without remounting the dock (`R-02`).
3. As a developer whose daemon restarts between approving a repair decision and launching the delegated agent, I want prepared role dispatches to recover automatically on worker sweep, so that the loop never stalls permanently (`R-03`).
4. As a workspace owner, I want `tutti plan issue loop-decision` invoked by an agent CLI to succeed only from the execution's owning `source_session_id`, so that unrelated or delegated sessions cannot advance or stop another execution's loop (`R-04`).
5. As a developer configuring roles in `TuttiModeOrchestratorPanel`, I want selecting or loading any role agent to populate its live models and reasoning efforts, and switching from Agent A to Agent B to clear Agent A's model and effort, so that incompatible provider model IDs never leak (`R-05`).
6. As a developer working inside a Git worktree (including nested worktrees or under a non-Git workspace root), I want typing `@` (even with an empty query) to scope to my active worktree first and boost modified/untracked files and Markdown specs ahead of main-checkout files (`R-06`).
7. As a developer preparing a Tutti Mode run, I want to configure Orchestrator roles during the plan `review` phase before execution starts, so that my chosen agents apply from the start of the run (`R-07`).
8. As a developer relying on independent review integrity, I want `GoalReview` verdict admission to reject verdicts whose snapshotted `(planRevisionId, baselineRef, worktreePath)` target binding has gone stale (`R-07`).
9. As a developer viewing Orchestrator settings, I want every visible control (`gateMode`, `maxRounds`, error banners) to have real, distinct behavior rather than silent no-ops or mismatched error copy (`R-07`, `R-08`, `R-09`).

## Implementation Decisions

### 1. Frontend Orchestrator Hook, Model Catalog, Panel & Dock (`R-01`, `R-02`, `R-05`, `R-07`, `R-08`)
- **Stale Closure Fix (`R-01`)**: In `useTuttiModeOrchestrator.decide`, include `visible.overrideAgentTargetId`, `visible.overrideModel`, and `visible.overrideReasoningEffort` in the `useCallback` dependency list so `roleTargetOverride` always reflects the user's current selection.
- **Live Event Subscription (`R-02`)**: In `useTuttiModeOrchestrator`, subscribe to `runtime.planIssues?.subscribeIssueUpdates(workspaceId, ...)` (filtering for `issueId`) and `runtime.subscribe(workspaceId, ...)` (reacting to `workflow_updated` and `connection_restored`) to trigger `getLoopState` refresh automatically.
- **Live Options Loading & Safe Target Reset (`R-05`)**:
  - Trigger `assignmentCatalog.loadAgentOptions(targetId)` whenever a role agent is selected in `TuttiModeOrchestratorPanel` and on initial hydration of saved `draft.roles` (deduplicated per target).
  - In both `updateOrchestratorRole` and `setRoleTargetOverride`, clear `model` and `reasoningEffort` to `""` whenever `agentTargetId` changes to a different value (not only when cleared to empty).
- **Pre-Run Access (`R-07`)**: Mount and enable `TuttiModeOrchestratorPanel` in `TuttiWorkflowDock` during `phase.kind === "review"` (with `issueId: null`, showing role/mode/cap configuration while hiding the active-execution gate section) as well as during `execution`.
- **Distinct Error Copy (`R-08`)**: Separate `validationError` (`invalid_rounds` -> `labels.invalidRounds`), `saveError` (`labels.saveFailed`), and `decisionError` (`labels.loopDecisionFailed` backed by its own i18n key in both `en` and `zh-CN`, keeping Chinese copy without trailing `。`).

### 2. Daemon Loop Durability, CLI Authorization, Target Fencing & Cap Sync (`R-03`, `R-04`, `R-07`, `R-09`)
- **Crash Recovery Wiring (`R-03`)**: Call `worker.Executions.RecoverRoleDispatches(ctx, workspaceID)` inside `Worker.sweep` alongside `RunWatchdog` and `RecoverReviewers` (ignoring `ErrServiceUnavailable`). Ensure idempotent `client_submit_id` replay prevents duplicate launches.
- **CLI Source-Session Authorization (`R-04`)**: Add an optional `SourceSessionID` field to `LoopDecisionInput` and `LoopDecisionAdmission`. Populate it from the CLI caller's session ID in `runIssueLoopDecision` (leave empty for authenticated desktop HTTP operator calls). In `getLoopDecisionFenceTx`, reject with a conflict/unauthorized error when `admission.SourceSessionID != ""` and `e.source_session_id != admission.SourceSessionID`.
- **TargetBinding Persistence & Verdict Fencing (`R-07`)**:
  - Persist the resolved `ReviewTargetBinding` (`plan_revision_id`, `baseline_ref`, `worktree_path`) onto the `GoalReview` record when the review is prepared/dispatched (additive SQLite migration).
  - On `AdmitTuttiModeReviewerVerdict`, compare the current resolved target binding against the review's snapshotted binding when a snapshot is present; reject admission if the worktree path, baseline ref, or plan revision diverged.
- **No Dead Controls (`R-07`, `R-09`)**:
  - In `recordVerdictLoopStateTx`, apply `settings.MaxRounds` on conflict (rather than scanning and writing back the stale row value) so mid-loop cap adjustments take effect immediately (`R-09`).
  - For `gateMode`: if `auto_until_decision_or_cap` is kept in UI, wire automatic `direct_repair` dispatch on non-Major `more_work_required` verdicts while `currentRound < maxRounds` (pausing on cap or inconclusive/Major); otherwise, if keeping manual confirmation only for this milestone, hide the `gateMode` selector from the UI and note the deferral. Prefer the smallest complete wiring in `tuttimodeexecution` only if it stays cleanly within `Worker`/verdict settlement without adding a new orchestration actor.

### 3. Worktree-First `@` File Mention Prioritization (`R-06`)
- **Worktree-Scoped Git Status**: In `local_files_search`, run `changedLocalFilePaths` against `searchRootPath` (the `within` directory) rather than workspace `rootPath`, resolving git-toplevel-relative paths back to logical paths under `rootPath` (handling Windows drive letters and case-insensitive prefixes).
- **Empty-Query `@` Support**: Allow `within` and `includeChangedFiles` to run on empty query (`""`) when `sessionCwd` is present in both `desktopRichTextAtService` and `daemon_files`, so typing `@` immediately surfaces active-worktree dirty files and spec/plan `.md` files first.
- **Preserve Nested Worktree Boundary**: In `resolveCurrentWorkspacePath` (`desktopWorkspaceFileMentionPresentation`), keep normalized `sessionCwd` as the active worktree boundary instead of widening it up to a parent registered `UserProject.path`, so main-checkout files do not tie with active worktree files.

### 4. Documentation (`R-10`)
- Fix the literal `\n` sequences in `docs/architecture/workspace-workflows.md` (`## Orchestrator Roles And The Goal Loop`) and update it if `TargetBinding` snapshot columns or `RecoverRoleDispatches` behavior changed.

### 5. Delivery Constraints
- **Producer -> Consumer contracts**:
  1. `TuttiModeOrchestratorPanel` -> `useTuttiModeOrchestrator` -> `decideTuttiModeLoop`: selecting a per-step override and clicking a gate button must transmit the exact `(agentTargetId, model, reasoningEffort)` in the HTTP payload.
  2. `Runtime issue/workflow events` -> `useTuttiModeOrchestrator`: receiving a verdict/workflow update event must refresh `loopState` and reveal the gate without remounting.
  3. `Worker.sweep` -> `RecoverRoleDispatches`: a `prepared` role dispatch left by a crash must be dispatched on the next sweep without creating duplicate sessions.
  4. `CLI loop-decision` -> `AdmitTuttiModeLoopDecision`: a non-owner `source_session_id` must be rejected; the owning `source_session_id` and desktop HTTP operator must succeed.
  5. `GoalReview` launch snapshot -> `AdmitTuttiModeReviewerVerdict`: mismatched `TargetBinding` must be rejected.
  6. `sessionCwd` -> `DesktopRichTextAtService` -> `daemon_files` -> `local_files_search`: empty-query `@` and nested worktrees must boost worktree dirty/spec files above main-checkout files on both Windows and POSIX paths.
- **Unchanged boundaries**: `packages/agent/host/` must remain untouched (`pnpm check:agent-host-boundary` passing); manual Handoff (`resolveDesktopAgentHandoffSession`, `daemon_agent_session_handoffs.go`) must remain unchanged.

## Testing Decisions

- **Guiding principle**: Add focused regression tests that would have failed before each fix, testing public seams rather than internal helpers. Follow `$tutti-test-audit` when authoring or editing tests.
- **Seam 1 — Agent-GUI Orchestrator Hook & Panel Seam** (prior art: `packages/agent/gui/workspaceWorkflow/tuttiModePlan/TuttiModeOrchestratorPanel.spec.tsx`, `tuttiModeOrchestratorPanelModel.spec.ts`, `packages/agent/gui/agent-gui/agentGuiNode/TuttiWorkflowDock.spec.tsx`):
  - `R-01`: Select an override agent/model/effort, submit a loop decision, and assert `decideLoop` receives the exact `roleTargetOverride`.
  - `R-02`: Mount with `loopState: null`, emit an issue/workflow update event after a verdict, and assert the pending gate renders without remounting.
  - `R-05`: Select a role agent and assert `loadAgentOptions` is called; swap from Agent A (with model/effort set) to Agent B and assert `model` and `reasoningEffort` reset to `""`.
  - `R-07` / `R-08`: Assert `TuttiWorkflowDock` renders the Orchestrator panel during `review` phase, and distinct error labels render for `invalid_rounds` vs save error vs decision error.
- **Seam 2 — Daemon Execution, Worker, CLI & Store Seam** (prior art: `services/tuttid/service/tuttimodeexecution/role_dispatch_service_test.go`, `loop_service_test.go`, `conformance/orchestrator_loop_scenarios.go`, `services/tuttid/service/cli/providers/tuttimodeplan/loop_decision_command_test.go`, `services/tuttid/data/workspace/sqlite_tutti_mode_loop_test.go`):
  - `R-03`: Seed a `prepared` role dispatch, run `Worker.sweep`, and assert it dispatches once idempotently.
  - `R-04`: Invoke CLI `loop-decision` from a non-owner session and assert rejection; invoke from owner session and assert admission.
  - `R-07` / `R-09`: Snapshot `ReviewTargetBinding` at review launch and assert verdict admission rejects a diverged binding; update `maxRounds` mid-loop and assert the new cap applies on next verdict.
- **Seam 3 — Worktree `@` Search & Mention Seam** (prior art: `services/tuttid/data/workspace/local_files_status_test.go`, `services/tuttid/api/workspace/files_test.go`, `apps/desktop/src/renderer/src/features/rich-text-at/services/internal/desktopRichTextAtService.test.ts`):
  - `R-06`: Verify `changedLocalFilePaths` on a worktree `within` under a non-Git workspace root; verify empty-query `@` boosts dirty/spec worktree files; verify a nested worktree does not widen `isCurrentWorkspace` to main-checkout sibling files (including Windows drive-letter paths).
- **Smoke & Quality Gates**:
  - Run the targeted Go suites (`./biz/orchestratorprofile/...`, `./biz/tuttimodeexecution/...`, `./service/tuttiorchestrator/...`, `./service/tuttimodeexecution -run "Loop|RoleDispatch|ReviewerRole|Orchestrator|Prompt|Worker"`, `./service/cli/providers/tuttimodeplan/...`, `./api/workspace/...`, `./data/workspace -run "Orchestrator|Loop|RoleDispatch|LocalFilesStatus|Handoff"`), Desktop node seam tests, Agent-GUI vitest seam tests, `pnpm typecheck`, `pnpm lint:ts`, and `pnpm check:agent-host-boundary`.
  - Leave full Windows user-operation acceptance (`my-testing` on `.tmp/dsh-local-preview`) for independent review after repair completion.

## Out of Scope

- Refactoring `packages/agent/host/` or single-session `/goal`.
- Fixing the 2 pre-existing Windows-vs-macOS TCC test failures in `services/tuttid/data/workspace/local_files_test.go`.
- Modifying manual Handoff behavior (`resolveDesktopAgentHandoffSession`, `daemon_agent_session_handoffs.go`) or DSH/Antigravity extension packaging.
- Committing, merging, or pushing changes without explicit user authorization.

## Further Notes

- For `R-07` (`gateMode`): confirm whether to wire `auto_until_decision_or_cap` auto-repair in this pass or temporarily hide the selector until a later pass; default to hiding dead controls only if full wiring would introduce new actor/concurrency complexity.
- Keep all modified business-code files `<= 800` lines and Chinese UI strings free of trailing `。`.

---

## Implementation Handoff

- **Repository & Baseline**:
  - Repo: `tutti`, branch `tutti-dsh-windows`, base commit `8d117dc`.
  - Active worktree containing the first-pass implementation and all required uncommitted/untracked inputs: `%USERPROFILE%\.codex\worktrees\tutti-dsh-windows\tutti`.
  - If executing on a machine without those uncommitted worktree changes, stop and report the missing worktree state before making edits.
- **Worktree Instructions**:
  - Reuse `%USERPROFILE%\.codex\worktrees\tutti-dsh-windows\tutti` directly without discarding existing uncommitted/untracked files (DSH/Antigravity extensions, Handoff pairing, first-pass Orchestrator/Loop implementation).
  - Report the final worktree path to the user upon completion.
- **Scope, Constraints & Verification**:
  - Execute the repairs defined in **Implementation Decisions** (§1–§4) honoring **Delivery Constraints** (§5) and **Out of Scope**.
  - Add and pass the regression tests at the 3 seams in **Testing Decisions** plus the listed smoke/typecheck/lint/boundary checks, then **stop and report** actual evidence (do not commit, merge, or run independent review yourself).
- **Review Readiness**:
  - Keep the final worktree intact so an independent reviewer can verify this repair spec, the original review findings (`R-01`–`R-10`), and the final worktree state directly without requiring executor chat logs or an extra handoff file.
