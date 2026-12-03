import { useEffect, useRef } from "react";
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  SegmentBar
} from "@tutti-os/ui-system";
import type {
  TuttiModeLoopDecision,
  TuttiModeLoopStateSnapshot,
  TuttiModeOrchestratorAssignment,
  TuttiModeOrchestratorProfile,
  TuttiModeOrchestratorRole
} from "../workspaceWorkflowRuntime";
import type { TuttiModePlanAssignmentCatalog } from "./useTuttiModePlanPanels";
import {
  TUTTI_MODE_ORCHESTRATOR_MAX_ROUNDS,
  TUTTI_MODE_ORCHESTRATOR_MIN_ROUNDS,
  TUTTI_MODE_ORCHESTRATOR_ROLES,
  orchestratorGateDecisionAvailability,
  type TuttiModeOrchestratorDraft
} from "./tuttiModeOrchestratorPanelModel";

const INHERIT_VALUE = "__inherit__";

export interface TuttiModeOrchestratorPanelLabels {
  title: string;
  description: string;
  roleLabel: Record<TuttiModeOrchestratorRole, string>;
  agent: string;
  model: string;
  reasoningEffort: string;
  inherit: string;
  noAgents: string;
  executionMode: string;
  executionModeSingle: string;
  executionModeMulti: string;
  maxLoopRounds: string;
  gateMode: string;
  gateModeConfirm: string;
  gateModeAuto: string;
  save: string;
  saving: string;
  saved: string;
  invalidRounds: string;
  modelWithoutTarget: string;
  saveFailed: string;
  loopTitle: string;
  loopRound: (current: string, max: string) => string;
  loopNoGate: string;
  loopGateReview: string;
  loopGateCap: string;
  decideDirect: string;
  decideArchitecture: string;
  decideStop: string;
  deciding: string;
  dispatchDispatched: string;
  dispatchSkipped: string;
  dispatchFailed: string;
  overrideLabel: string;
  loopDecisionFailed: string;
  loopUnavailable: string;
}

export function TuttiModeOrchestratorPanel({
  assignmentCatalog,
  canSave,
  deciding,
  draft,
  decisionError,
  dispatchError,
  dispatchStatus,
  labels,
  loopState,
  onDecide,
  onExecutionModeChange,
  onMaxLoopRoundsChange,
  onOverrideChange,
  onSave,
  onUpdateRole,
  overrideAgentTargetId,
  overrideModel,
  overrideReasoningEffort,
  saveError,
  savedVersion,
  saving,
  showLoopGate,
  validationError
}: {
  assignmentCatalog: TuttiModePlanAssignmentCatalog;
  canSave: boolean;
  deciding: boolean;
  dispatchError: string;
  dispatchStatus: string;
  draft: TuttiModeOrchestratorDraft;
  decisionError: unknown;
  saveError: unknown;
  showLoopGate: boolean;
  validationError: "invalid_rounds" | "model_without_target" | null;
  overrideAgentTargetId: string;
  overrideModel: string;
  overrideReasoningEffort: string;
  labels: TuttiModeOrchestratorPanelLabels;
  loopState: TuttiModeLoopStateSnapshot | null;
  onDecide(decision: TuttiModeLoopDecision): void;
  onExecutionModeChange(
    mode: TuttiModeOrchestratorProfile["executionMode"]
  ): void;
  onMaxLoopRoundsChange(rounds: number): void;
  onOverrideChange(patch: Partial<TuttiModeOrchestratorAssignment>): void;
  onSave(): void;
  onUpdateRole(
    role: TuttiModeOrchestratorRole,
    patch: Partial<TuttiModeOrchestratorAssignment>
  ): void;
  savedVersion: number;
  saving: boolean;
}): React.JSX.Element {
  const agents = assignmentCatalog.agents ?? [];
  const overrideOptions = overrideAgentTargetId
    ? assignmentCatalog.optionsByAgentId[overrideAgentTargetId]
    : undefined;
  const gates = orchestratorGateDecisionAvailability(loopState);
  const loadedTargetsRef = useRef<Set<string>>(new Set());
  useEffect(() => {
    for (const role of TUTTI_MODE_ORCHESTRATOR_ROLES) {
      const targetId = draft.roles[role]?.agentTargetId;
      if (!targetId || loadedTargetsRef.current.has(targetId)) continue;
      loadedTargetsRef.current.add(targetId);
      assignmentCatalog.loadAgentOptions(targetId);
    }
  }, [assignmentCatalog, draft.roles]);
  return (
    <Card
      size="sm"
      className="w-full pt-2!"
      data-testid="tutti-orchestrator-panel"
    >
      <CardHeader className="gap-1">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[13px] font-medium text-foreground">
            {labels.title}
          </span>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            disabled={!canSave}
            data-testid="tutti-orchestrator-save"
            onClick={onSave}
          >
            {saving ? labels.saving : labels.save}
          </Button>
        </div>
        <p className="text-[11px] text-muted-foreground">
          {labels.description}
        </p>
      </CardHeader>
      <CardContent className="grid gap-3">
        <div className="grid gap-2">
          {TUTTI_MODE_ORCHESTRATOR_ROLES.map((role) => {
            const assignment = draft.roles[role] ?? {
              agentTargetId: "",
              model: "",
              reasoningEffort: ""
            };
            const options = assignment.agentTargetId
              ? assignmentCatalog.optionsByAgentId[assignment.agentTargetId]
              : undefined;
            return (
              <div
                key={role}
                className="grid grid-cols-[7.5rem_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)] items-center gap-2"
                data-testid={`tutti-orchestrator-role-${role}`}
              >
                <span className="truncate text-[11px] font-medium text-muted-foreground">
                  {labels.roleLabel[role]}
                </span>
                <RoleSelect
                  ariaLabel={labels.agent}
                  emptyLabel={
                    agents.length === 0 ? labels.noAgents : labels.agent
                  }
                  value={assignment.agentTargetId}
                  options={agents.map((agent) => ({
                    label: agent.label,
                    value: agent.agentTargetId
                  }))}
                  inheritLabel={labels.inherit}
                  onChange={(value) => {
                    if (value) {
                      assignmentCatalog.loadAgentOptions(value);
                    }
                    onUpdateRole(role, { agentTargetId: value });
                  }}
                />
                <RoleSelect
                  ariaLabel={labels.model}
                  emptyLabel={labels.model}
                  value={assignment.model}
                  options={(options?.models ?? []).map((model) => ({
                    label: model.label,
                    value: model.value
                  }))}
                  inheritLabel={labels.inherit}
                  onChange={(value) => onUpdateRole(role, { model: value })}
                />
                <RoleSelect
                  ariaLabel={labels.reasoningEffort}
                  emptyLabel={labels.reasoningEffort}
                  value={assignment.reasoningEffort}
                  options={(options?.reasoningEfforts ?? []).map((effort) => ({
                    label: effort.label,
                    value: effort.value
                  }))}
                  inheritLabel={labels.inherit}
                  onChange={(value) =>
                    onUpdateRole(role, { reasoningEffort: value })
                  }
                />
              </div>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <span className="text-[11px] font-medium text-muted-foreground">
            {labels.executionMode}
          </span>
          <SegmentBar
            segments={[
              {
                label: labels.executionModeSingle,
                testId: "tutti-orchestrator-execution-single",
                value: "single_agent"
              },
              {
                label: labels.executionModeMulti,
                testId: "tutti-orchestrator-execution-multi",
                value: "multi_agent"
              }
            ]}
            value={draft.executionMode}
            onValueChange={(value) =>
              onExecutionModeChange(
                value as TuttiModeOrchestratorProfile["executionMode"]
              )
            }
          />
          <span className="text-[11px] font-medium text-muted-foreground">
            {labels.maxLoopRounds}
          </span>
          <Input
            aria-label={labels.maxLoopRounds}
            type="number"
            min={TUTTI_MODE_ORCHESTRATOR_MIN_ROUNDS}
            max={TUTTI_MODE_ORCHESTRATOR_MAX_ROUNDS}
            value={draft.maxLoopRounds}
            className="h-7 w-16"
            data-testid="tutti-orchestrator-max-rounds"
            onChange={(event) =>
              onMaxLoopRoundsChange(Number(event.target.value))
            }
          />
        </div>

        {showLoopGate ? (
          <div
            className="grid gap-2 rounded-lg border border-[var(--line-2)] bg-muted/30 px-3 py-2"
            data-testid="tutti-orchestrator-loop"
          >
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-medium text-foreground">
                {labels.loopTitle}
              </span>
              {loopState ? (
                <Badge variant="secondary" size="sm">
                  {labels.loopRound(
                    String(loopState.currentRound),
                    String(loopState.maxRounds)
                  )}
                </Badge>
              ) : (
                <span className="text-[11px] text-muted-foreground">
                  {labels.loopUnavailable}
                </span>
              )}
              {loopState?.pendingGate === "review_verdict" ? (
                <span className="text-[11px] text-muted-foreground">
                  {labels.loopGateReview}
                </span>
              ) : null}
              {loopState?.pendingGate === "cap_reached" ? (
                <span className="text-[11px] text-[var(--state-warning)]">
                  {labels.loopGateCap}
                </span>
              ) : null}
              {loopState && !loopState.pendingGate ? (
                <span className="text-[11px] text-muted-foreground">
                  {labels.loopNoGate}
                </span>
              ) : null}
            </div>
            {loopState?.pendingGate ? (
              <div
                className="flex flex-wrap items-center gap-2"
                data-testid="tutti-orchestrator-override"
              >
                <span className="text-[11px] text-muted-foreground">
                  {labels.overrideLabel}
                </span>
                <RoleSelect
                  ariaLabel={labels.overrideLabel}
                  emptyLabel={labels.inherit}
                  value={overrideAgentTargetId}
                  options={agents.map((agent) => ({
                    label: agent.label,
                    value: agent.agentTargetId
                  }))}
                  inheritLabel={labels.inherit}
                  onChange={(value) => {
                    if (value) {
                      assignmentCatalog.loadAgentOptions(value);
                    }
                    onOverrideChange({ agentTargetId: value });
                  }}
                />
                <RoleSelect
                  ariaLabel={labels.model}
                  emptyLabel={labels.inherit}
                  value={overrideModel}
                  options={
                    overrideOptions?.models.map((model) => ({
                      label: model.label,
                      value: model.value
                    })) ?? []
                  }
                  inheritLabel={labels.inherit}
                  onChange={(value) => onOverrideChange({ model: value })}
                />
                <RoleSelect
                  ariaLabel={labels.reasoningEffort}
                  emptyLabel={labels.inherit}
                  value={overrideReasoningEffort}
                  options={
                    overrideOptions?.reasoningEfforts.map((effort) => ({
                      label: effort.label,
                      value: effort.value
                    })) ?? []
                  }
                  inheritLabel={labels.inherit}
                  onChange={(value) =>
                    onOverrideChange({ reasoningEffort: value })
                  }
                />
              </div>
            ) : null}
            <div className="flex flex-wrap items-center gap-2">
              {(
                [
                  ["direct_repair", labels.decideDirect],
                  ["architecture_then_repair", labels.decideArchitecture],
                  ["stop_for_manual", labels.decideStop]
                ] as const
              ).map(([decision, label]) => {
                const availability = gates.find(
                  (item) => item.decision === decision
                );
                return (
                  <Button
                    key={decision}
                    type="button"
                    size="sm"
                    variant={
                      decision === "stop_for_manual" ? "secondary" : "default"
                    }
                    disabled={deciding || !availability?.enabled}
                    data-testid={`tutti-orchestrator-decide-${decision}`}
                    onClick={() => onDecide(decision)}
                  >
                    {deciding ? labels.deciding : label}
                  </Button>
                );
              })}
            </div>
          </div>
        ) : null}

        {dispatchStatus === "dispatched" ? (
          <p className="text-[11px] text-[var(--state-success)]">
            {labels.dispatchDispatched}
          </p>
        ) : null}
        {dispatchStatus === "failed" ? (
          <p className="text-[11px] text-[var(--state-danger)]">
            {labels.dispatchFailed}
            {dispatchError ? `: ${dispatchError}` : ""}
          </p>
        ) : null}
        {dispatchStatus === "skipped_no_role" ? (
          <p className="text-[11px] text-muted-foreground">
            {labels.dispatchSkipped}
          </p>
        ) : null}
        {validationError ? (
          <p className="text-[11px] text-[var(--state-danger)]">
            {validationError === "model_without_target"
              ? labels.modelWithoutTarget
              : labels.invalidRounds}
          </p>
        ) : null}
        {saveError ? (
          <p className="text-[11px] text-[var(--state-danger)]">
            {labels.saveFailed}
          </p>
        ) : null}
        {decisionError ? (
          <p className="text-[11px] text-[var(--state-danger)]">
            {labels.loopDecisionFailed}
          </p>
        ) : null}
        {savedVersion > 0 && !canSave && !saving ? (
          <p className="text-[11px] text-[var(--state-success)]">
            {labels.saved}
          </p>
        ) : null}
      </CardContent>
    </Card>
  );
}

function RoleSelect({
  ariaLabel,
  emptyLabel,
  inheritLabel,
  onChange,
  options,
  value
}: {
  ariaLabel: string;
  emptyLabel: string;
  inheritLabel: string;
  onChange(value: string): void;
  options: readonly { label: string; value: string }[];
  value: string;
}): React.JSX.Element {
  return (
    <Select
      value={value || INHERIT_VALUE}
      onValueChange={(next) => onChange(next === INHERIT_VALUE ? "" : next)}
    >
      <SelectTrigger size="sm" aria-label={ariaLabel} className="w-full">
        <SelectValue placeholder={emptyLabel} />
      </SelectTrigger>
      <SelectContent style={{ zIndex: "var(--z-panel-popover)" }}>
        <SelectItem value={INHERIT_VALUE}>{inheritLabel}</SelectItem>
        {options.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
