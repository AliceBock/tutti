# Tutti × My Superpowers: Role-Based Orchestrator, Goal-Loop Pipeline, and Worktree-First `@` Mentions

## Problem Statement

Users running multiple local coding agents in Tutti (such as Codex, DeepSeek Harness, and Google Antigravity) follow the `my-superpowers` delivery discipline: planning, single- or multi-agent execution in a dedicated Git worktree, independent read-only review, optional structural decomposition when findings expose coupling, and targeted repair.

Today, three frictions break this workflow:
1. **No configurable role-to-agent orchestration**: Tutti Mode can materialize plans, dispatch tasks, and launch a read-only `GoalReview`, but there is no user-facing Orchestrator configuration to assign—and freely swap—`(agentTargetId, model, reasoningEffort)` per workflow role (`planner`, `executor`, `reviewer`, `repair_planner`, and optional `architecture_advisor`).
2. **No goal-bounded review-to-repair loop with optional architecture decomposition**: After execution settles and `GoalReview` returns `more_work_required`, Tutti does not cleanly carry the original `PlanRevision`, baseline, and actual worktree state into independent review, nor does it provide a bounded loop gate where the user can choose between direct repair (`my-fixing-issues`) and inserting `my-improve-codebase-architecture` before repair planning/execution.
3. **High friction when referencing worktree artifacts via `@`**: In worktree-based handoffs and reviews, `@` file mentions do not prioritize the active session's worktree or its modified/spec files, forcing users to hunt through unrelated paths across the workspace.

## Solution

Extend Tutti Mode's workspace workflow and desktop mention experience with three tightly scoped capabilities while preserving Tutti's existing `Agent Host` / `TuttiExecution` ownership boundaries:

1. **Role-Based Orchestrator Configuration**: Introduce a workspace-level (with per-workflow override) role assignment table binding each `my-superpowers` stage role to a live `(agentTargetId, model, reasoningEffort)` tuple from `agent list` / `composer-options`, plus explicit execution mode (`single_agent` vs `multi_agent`) and loop controls (`maxLoopRounds`, `gateMode`). Any role's agent can be changed before a run or between loop rounds.
2. **Goal-Bounded Review-to-Repair Loop**: Anchor the outer delivery goal on `WorkspaceWorkflow` / `TuttiExecution` (not single-session `/goal`). Pass `PlanRevision`, baseline commit, and active worktree path/state into read-only `GoalReview`. On `more_work_required`, enter a Loop Decision Gate allowing either direct repair (`my-fixing-issues`) or an optional `my-improve-codebase-architecture` decomposition pass before generating the next execution revision (`graph_revision + 1`) and re-entering execution.
3. **Worktree-First `@` File Prioritization**: Scope and rank `@` file mention results so files inside the active session's worktree (`cwd`) appear first, with dirty/untracked files and Markdown plan/spec documents boosted to the top.

## User Stories

1. As a developer using Tutti, I want to configure which `(agent, model, reasoningEffort)` runs each workflow role (`planner`, `executor`, `reviewer`, `repair_planner`, `architecture_advisor`), so that I can pair my preferred agents for each stage without hardcoding any provider.
2. As a developer, I want to swap the assigned agent, model, or reasoning effort for any upcoming stage or loop round, so that I can switch between Codex, DeepSeek Harness, Antigravity, or other registered agents mid-delivery.
3. As a developer, I want to explicitly choose between single-agent execution (`my-writing-plan` -> `my-executing-plan`) and multi-agent execution (`my-writing-plan` -> `my-to-tickets` -> `my-executing-agent-plan`), so that `my-to-tickets` is only invoked when parallel multi-worker execution is actually intended.
4. As a developer, I want the outer delivery goal to track the original user intent, acceptance criteria, active `PlanRevision`, baseline commit, dedicated worktree path, and current `loopRound`, so that every stage operates against the same authoritative target.
5. As a developer, I want execution settlement to pass the original `PlanRevision`, baseline, and actual worktree path/state to the read-only `GoalReview` session, so that the reviewer can verify the real changes under `my-code-review` without needing executor chat logs.
6. As a developer, I want the independent reviewer to default to a fresh read-only session (and prefer a different agent/session from the round's executor when configured), so that review independence is preserved.
7. As a developer, I want the loop to converge and stop cleanly when `GoalReview` returns `goal_satisfied`, leaving merge/publish strictly to my explicit authorization.
8. As a developer, I want a Loop Decision Gate when `GoalReview` returns `more_work_required` or `inconclusive`, so that I can choose between direct targeted repair (`my-fixing-issues`) or running `my-improve-codebase-architecture` first.
9. As a developer, I want `my-improve-codebase-architecture` to run as an optional, selectable step between review and repair using my chosen agent/model/reasoning effort, so that structural coupling or hard design conflicts are decomposed cleanly before repair execution.
10. As a developer, I want repair planning after review (or after architecture decomposition) to feed into either single-agent repair or `my-to-tickets` multi-agent repair as `graph_revision + 1`, so that the loop reuses Tutti's existing execution ledger and checkpoint model.
11. As a developer, I want a configurable `maxLoopRounds` cap and pause-on-Major-decision rule, so that an automated loop cannot spin indefinitely or silently alter agreed scope.
12. As a developer, I want the manual Handoff flow to remain lightweight and compatible with self-contained plans (passing only the draft and source reference, without AI-summarizing the full chat), so that manual point-to-point handoff stays fast and token-efficient.
13. As a developer working inside a Git worktree, I want `@` file search in the composer to prioritize files in the active session's worktree over other workspace directories, so that I do not accidentally mention a file from the main checkout or a different worktree.
14. As a developer preparing a handoff or review prompt, I want modified/untracked files and Markdown spec/plan files in the current worktree to rank at the top of `@` results, so that I can reference the active plan or changed files immediately.

## Implementation Decisions

### 1. Ownership & Architectural Boundaries
- **Daemon business core (`services/tuttid/biz/tuttimodeexecution` & `services/tuttid/service/tuttimodeexecution`)** owns the durable outer `GoalLoop` state, role assignment resolution, loop round counter, review-to-repair gate transitions, and `graph_revision` advancement.
- **Agent Host (`packages/agent/host`)** remains the sole owner of Agent Session and Turn lifecycles. Do not repurpose single-session `/goal` (`GoalAdapter`) for cross-agent orchestration; outer workflow loops must stay in Tutti Mode Execution and delegate session creation/dispatch through the existing adapter surfaces.
- **Desktop renderer (`apps/desktop`)** owns only the Orchestrator configuration UI, Loop Decision Gate controls, and `@` mention presentation/ranking; it contains no workflow state machine logic.
- **OpenAPI-first contract**: Update `services/tuttid/api/openapi/tuttid.v1.yaml` and regenerate daemon/TS clients before adding or changing HTTP endpoints for role bindings, loop gate decisions, or worktree-scoped file queries.
- **Windows platform compatibility**: All worktree path normalization, Git status inspection, and path comparisons must remain platform-neutral and be verified on both Windows (`\` / drive letters / case-insensitive paths) and POSIX semantics.

### 2. Orchestrator Role Assignment Schema & Routing
- Define a durable `OrchestratorRoleProfile` (workspace default + per-workflow/per-round override) mapping each role key (`planner`, `executor`, `reviewer`, `repair_planner`, `architecture_advisor`) to:
  - `agentTargetId` (validated against live launchable targets; never hardcoded to a specific provider)
  - `model` (optional; validated against target's `composer-options`)
  - `reasoningEffort` (optional; validated against target's supported effort levels)
- Include workflow-level execution settings:
  - `executionMode`: `single_agent` | `multi_agent` (determines whether `my-to-tickets` is part of the plan/repair-to-execution bridge)
  - `maxLoopRounds`: positive integer (default `2`)
  - `gateMode`: `confirm_each_transition` | `auto_until_decision_or_cap`
- Update the runtime skill template (`tutti-model-allocation`) so automatic recommendations respect configured role defaults as hard constraints while still allowing per-node user overrides.

### 3. Goal-Loop State Machine & Review-to-Repair Gate
- Extend `TuttiExecution` durable state with:
  - `TargetBinding`: `{ planRevisionId, baselineRef, worktreePath }`
  - `LoopState`: `{ currentRound, maxRounds, lastVerdict, pendingGateKind }`
- **Review Context Injection**: When `tutti_mode_goal_review` launches the read-only reviewer session (`tuttiModeReviewerAgentAdapter`), include `TargetBinding` (`planRevisionId`/path, `baselineRef`, `worktreePath`) and the round's settlement evidence in the launch prompt alongside the existing read-only `issue-manager.*` and `tutti-goal-review.goal-review.verdict` capabilities. Enforce `permissionModeID = "read-only"` and use the configured `reviewer` role's `(agentTargetId, model, reasoningEffort)`.
- **Loop Decision Gate**: When `SubmitReviewerVerdict` records `more_work_required` (or `inconclusive`), instead of terminating or forcing a fixed repair path:
  - If `currentRound >= maxRounds` or the verdict flags a Major scope/contract decision, pause in an explicit user-decision state.
  - Otherwise, present/accept a typed Loop Decision (`direct_repair` | `architecture_then_repair` | `stop_for_manual`), allowing optional role-target override for the next step:
    - `direct_repair`: dispatch `repair_planner` (or directly `executor` in single-agent mode) with the selected Finding IDs under `my-fixing-issues`, advance `graph_revision + 1`, and increment `currentRound`.
    - `architecture_then_repair`: dispatch `architecture_advisor` (read-only analysis under `my-improve-codebase-architecture`) with the review report, `TargetBinding`, and affected callers; attach its structural decomposition output to the repair planning input, then advance to `repair_planner` (`my-fixing-issues`, plus `my-to-tickets` only when `executionMode == multi_agent`) -> `executor`.
  - When `SubmitReviewerVerdict` records `goal_satisfied`, mark the execution goal satisfied and stop without merging or publishing.

### 4. Worktree-First `@` File Mention Prioritization
- Producer: the active Agent session metadata (`cwd` / bound worktree path) and daemon workspace file search/listing endpoint.
- Consumer: `DesktopRichTextAtService` file mention contributor and `AgentGUINode` mention search controller.
- Behavior:
  - Pass the active session's normalized `cwd` / worktree root into the file mention query when available.
  - Partition results into **Active Worktree** vs **Other Workspace Locations** (rendering Active Worktree matches first, with clear relative paths).
  - Within the Active Worktree, apply deterministic tie-break ranking: (1) modified/untracked files from lightweight worktree status, (2) plan/spec Markdown documents (`docs/specs/**`, `docs/plans/**`, `*.md`), (3) standard fuzzy match score.
  - If the session has no bound worktree or Git status is unavailable, gracefully fall back to the existing workspace file search without errors.

### 5. Delivery Constraints
- **Producer -> Consumer contracts**:
  1. Orchestrator Role Profile -> `tuttimodeexecution` dispatcher & `tuttiModeReviewerAgentAdapter`: changing any role's `(agentTargetId, model, reasoningEffort)` must take effect on the very next dispatched stage without restarting `tuttid` or losing existing session history.
  2. `TuttiExecution` `TargetBinding` -> `tutti_mode_goal_review` launch prompt: reviewer prompt must always carry the exact `PlanRevision`, baseline, and worktree path from the settled round; stale target bindings must be rejected on verdict admission.
  3. Loop Decision Gate -> `tuttimodeexecution` SQLite ledger: idempotent request handling (`RequestID` + `InputSHA256`) must preserve replay safety and never double-dispatch `architecture_advisor` or `executor`.
  4. Active session `cwd` -> `DesktopRichTextAtService`: worktree-scoped ranking must not break `@` mentions for sessions with `noProject: true` or non-Git folders.
- **Unchanged behavior**: Existing manual Handoff (`resolveDesktopAgentHandoffSession` + `daemon_agent_session_handoffs.go`) continues to reuse `(sourceSession, targetAgent)` pairs and inject only editable drafts + references without AI chat summarization.

## Testing Decisions

- **Guiding principle**: Test externally observable state transitions, API contracts, idempotency, and rendered mention ordering at the highest stable seam; avoid asserting internal SQLite row layouts or private helper calls.
- **Primary Test Seams (confirm before implementation)**:
  1. **Seam 1 — `tuttimodeexecution` Conformance & Service Seam** (prior art: `services/tuttid/service/tuttimodeexecution/conformance/review_scenarios.go` and `review_completion_scenarios.go`):
     - Verify `single_agent` vs `multi_agent` dispatch routing;
     - Verify role-to-`(agentTargetId, model, reasoningEffort)` resolution and mid-loop agent swapping;
     - Verify `GoalReview` launch payload includes `PlanRevision`, baseline, and worktree path in read-only mode;
     - Verify `more_work_required` -> Loop Decision Gate (`direct_repair` vs `architecture_then_repair`) -> `graph_revision + 1` -> next round -> `goal_satisfied` convergence, plus `maxLoopRounds` cap and idempotent replay.
  2. **Seam 2 — Daemon HTTP / OpenAPI Contract Seam** (prior art: `services/tuttid/api/daemon_tutti_mode_goal_review_contract_test.go`):
     - Verify persisting/reading Orchestrator role profiles and submitting Loop Gate decisions over the generated OpenAPI handlers.
  3. **Seam 3 — Desktop `@` Mention Service Seam** (prior art: `apps/desktop/src/renderer/src/features/rich-text-at/services/internal/desktopRichTextAtService.test.ts`):
     - Verify worktree-first ordering, dirty/spec-file boosting, Windows & POSIX path normalization, and fallback when `cwd` is null or non-Git.
- **User-Operation Acceptance (`my-testing`)**:
  - In the Windows local preview (`.tmp/dsh-local-preview` with DSH + Antigravity + Codex registered): configure Planner = Antigravity/Codex, Executor = DSH, Reviewer = Codex/Antigravity, run one bounded loop with `architecture_then_repair` selected on round 1, swap Executor on round 2, and confirm `@` inside the worktree session ranks the modified/spec files first.
- **Quality & Validation Gates**:
  - Follow `tutti`'s `AGENTS.md` validation policy (`pnpm check:changed`, Go tests for `services/tuttid/...`, `pnpm check:agent-host-boundary`, and `$tutti-test-audit` when authoring/modifying tests). Record any pre-existing Windows baseline failures separately with provenance.

## Out of Scope

- Replacing or modifying single-session `/goal` (`packages/agent/host/goal_control.go`) to perform cross-agent orchestration.
- Adding AI-powered chat transcript summarization to the manual Handoff button.
- Automatic Git merge, branch deletion, or remote push after `goal_satisfied` (remains strictly user-authorized).
- Publishing tickets to external issue trackers (e.g., Linear/GitHub Issues) unless explicitly authorized separately.

## Further Notes

- Reuse existing `@tutti-os/ui-system` components, semantic tokens, and i18n keys (remembering `AGENTS.md`'s rule: Chinese UI copy must not end with `。`).
- Keep business-code files at or below 800 lines per `file-length-limit`.
- Update durable architecture docs (`docs/architecture/workspace-workflows.md` and `docs/architecture/agent-reference-sources.md`) in the same change once behavior lands.

---

## Implementation Handoff

- **Repository & Baseline**:
  - Repo: `tutti` (branch `tutti-dsh-windows`, base commit `8d117dc`).
  - Existing active worktree with required uncommitted/untracked inputs (DSH & Antigravity extensions, Handoff pairing, `@` mention fixes): `%USERPROFILE%\.codex\worktrees\tutti-dsh-windows\tutti`.
  - If executing on another machine where those uncommitted changes are absent, stop and report the missing local extension/handoff inputs before proceeding.
- **Worktree Instructions**:
  - Reuse the existing dedicated worktree `%USERPROFILE%\.codex\worktrees\tutti-dsh-windows\tutti` (or branch a new dedicated Git worktree from its current state if explicitly requested by the user) without discarding existing uncommitted inputs.
  - Report the final worktree path to the user upon completion.
- **Scope, Constraints & Verification**:
  - Follow **Problem Statement**, **Solution**, **Implementation Decisions** (especially §1 Ownership Boundaries and §5 Delivery Constraints), and **Out of Scope** in this document.
  - Run focused tests at the seams defined in **Testing Decisions** and the applicable smoke suite on the final worktree state, then **stop and report** actual evidence (do not merge, commit without authorization, or start independent review yourself).
- **Review Readiness**:
  - Keep the final worktree intact (preserving all staged/unstaged/untracked changes) so an independent reviewer can verify this spec, the baseline, and the final worktree state directly without requiring executor chat logs or a separate summary.
