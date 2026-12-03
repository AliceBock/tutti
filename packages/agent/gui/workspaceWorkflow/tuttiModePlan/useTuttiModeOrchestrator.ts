import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useOptionalTuttiModePlanReviewRuntime } from "../workspaceWorkflowRuntime";
import type {
  TuttiModeLoopDecision,
  TuttiModeLoopStateSnapshot,
  TuttiModeOrchestratorAssignment,
  TuttiModeOrchestratorGateMode,
  TuttiModeOrchestratorProfile,
  TuttiModeOrchestratorRole
} from "../workspaceWorkflowRuntime";
import {
  cloneOrchestratorProfile,
  orchestratorProfilesEqual,
  setOrchestratorExecutionMode,
  setOrchestratorGateMode,
  updateOrchestratorRole,
  validateOrchestratorDraft,
  type TuttiModeOrchestratorDraft
} from "./tuttiModeOrchestratorPanelModel";

interface OrchestratorState {
  draft: TuttiModeOrchestratorDraft | null;
  saveError: unknown;
  decisionError: unknown;
  loading: boolean;
  loopState: TuttiModeLoopStateSnapshot | null;
  saving: boolean;
  deciding: boolean;
  scopeKey: string;
  savedProfile: TuttiModeOrchestratorProfile | null;
  savedVersion: number;
  dispatchStatus: string;
  dispatchError: string;
  overrideAgentTargetId: string;
  overrideModel: string;
  overrideReasoningEffort: string;
}

function emptyState(scopeKey: string): OrchestratorState {
  return {
    draft: null,
    saveError: null,
    decisionError: null,
    loading: false,
    loopState: null,
    saving: false,
    deciding: false,
    scopeKey,
    savedProfile: null,
    savedVersion: 0,
    dispatchStatus: "",
    dispatchError: "",
    overrideAgentTargetId: "",
    overrideModel: "",
    overrideReasoningEffort: ""
  };
}

function newRequestId(): string {
  const cryptoApi = globalThis.crypto as { randomUUID?: () => string } | undefined;
  if (cryptoApi?.randomUUID) {
    return cryptoApi.randomUUID();
  }
  return `loop-decision-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

/**
 * Orchestrator role profile plus the durable review-to-repair gate for one
 * execution Issue. The daemon remains authoritative; this hook only drafts,
 * submits, and re-reads.
 */
export function useTuttiModeOrchestrator(input: {
  enabled?: boolean;
  issueId: string | null;
  workspaceId: string;
}): {
  decide(decision: TuttiModeLoopDecision): Promise<void>;
  dispatchError: string;
  dispatchStatus: string;
  dirty: boolean;
  validationError: ReturnType<typeof validateOrchestratorDraft>;
  saveError: unknown;
  decisionError: unknown;
  loading: boolean;
  loopState: TuttiModeLoopStateSnapshot | null;
  reload(): void;
  save(): Promise<void>;
  savedVersion: number;
  saving: boolean;
  deciding: boolean;
  setExecutionMode(mode: TuttiModeOrchestratorDraft["executionMode"]): void;
  setGateMode(mode: TuttiModeOrchestratorGateMode): void;
  setMaxLoopRounds(rounds: number): void;
  setRoleTargetOverride(patch: Partial<TuttiModeOrchestratorAssignment>): void;
  updateRole(
    role: TuttiModeOrchestratorRole,
    patch: Partial<TuttiModeOrchestratorAssignment>
  ): void;
  overrideAgentTargetId: string;
  overrideModel: string;
  overrideReasoningEffort: string;
  draft: TuttiModeOrchestratorDraft | null;
  canSave: boolean;
} {
  const runtime = useOptionalTuttiModePlanReviewRuntime();
  const enabled = input.enabled ?? true;
  const workspaceId = input.workspaceId.trim();
  const issueId = input.issueId?.trim() ?? "";
  const scopeKey =
    enabled && runtime?.orchestrator && workspaceId
      ? JSON.stringify([workspaceId, issueId])
      : "";
  const [state, setState] = useState<OrchestratorState>(() => emptyState(""));
  const [reloadSequence, setReloadSequence] = useState(0);
  const activeScopeRef = useRef("");

  useEffect(() => {
    activeScopeRef.current = scopeKey;
    if (!scopeKey || !runtime?.orchestrator) {
      setState(emptyState(scopeKey));
      return;
    }
    const orchestrator = runtime.orchestrator;
    let canceled = false;
    setState((current) => ({
      ...(current.scopeKey === scopeKey ? current : emptyState(scopeKey)),
      saveError: null,
      loading: true,
      scopeKey
    }));
    void (async () => {
      try {
        const profile = await orchestrator.getProfile({ workspaceId });
        const loopState = issueId
          ? await orchestrator.getLoopState({ workspaceId, issueId })
          : null;
        if (canceled || activeScopeRef.current !== scopeKey) return;
        setState({
          deciding: false,
          decisionError: null,
          dispatchError: "",
          dispatchStatus: "",
          overrideAgentTargetId: "",
          overrideModel: "",
          overrideReasoningEffort: "",
          draft: cloneOrchestratorProfile(profile),
          loading: false,
          loopState,
          saveError: null,
          saving: false,
          scopeKey,
          savedProfile: profile,
          savedVersion: 0
        });
      } catch (error) {
        if (canceled || activeScopeRef.current !== scopeKey) return;
        setState((current) => ({
          ...(current.scopeKey === scopeKey ? current : emptyState(scopeKey)),
          saveError: error,
          loading: false,
          scopeKey
        }));
      }
    })();
    return () => {
      canceled = true;
    };
  }, [issueId, reloadSequence, runtime, scopeKey, workspaceId]);

  // Live gate refresh: a GoalReview verdict or workflow update must reveal the
  // Loop Decision Gate without remounting the dock.
  useEffect(() => {
    if (!scopeKey || !runtime?.orchestrator || !issueId) {
      return;
    }
    const orchestrator = runtime.orchestrator;
    let canceled = false;
    const refreshLoopState = (): void => {
      void orchestrator
        .getLoopState({ workspaceId, issueId })
        .then((next) => {
          if (canceled || activeScopeRef.current !== scopeKey) return;
          setState((current) =>
            current.scopeKey === scopeKey
              ? { ...current, loopState: next }
              : current
          );
        })
        .catch(() => {
          // A transient read failure is repaired by the next event.
        });
    };
    const unsubscribeIssue = runtime.planIssues?.subscribeIssueUpdates(
      workspaceId,
      (update) => {
        if (update.issueId !== issueId) return;
        refreshLoopState();
      }
    );
    const unsubscribeWorkflow = runtime.subscribe(workspaceId, (update) => {
      if (
        update.kind !== "workflow_updated" &&
        update.kind !== "connection_restored"
      ) {
        return;
      }
      refreshLoopState();
    });
    return () => {
      canceled = true;
      unsubscribeIssue?.();
      unsubscribeWorkflow();
    };
  }, [issueId, runtime, scopeKey, workspaceId]);

  const reload = useCallback(
    () => setReloadSequence((current) => current + 1),
    []
  );

  const updateDraft = useCallback(
    (update: (draft: TuttiModeOrchestratorDraft) => TuttiModeOrchestratorDraft) => {
      setState((current) =>
        current.draft && current.scopeKey === scopeKey
          ? { ...current, draft: update(current.draft) }
          : current
      );
    },
    [scopeKey]
  );

  const updateRole = useCallback(
    (
      role: TuttiModeOrchestratorRole,
      patch: Partial<TuttiModeOrchestratorAssignment>
    ) => updateDraft((draft) => updateOrchestratorRole(draft, role, patch)),
    [updateDraft]
  );
  const setExecutionMode = useCallback(
    (mode: TuttiModeOrchestratorDraft["executionMode"]) =>
      updateDraft((draft) => setOrchestratorExecutionMode(draft, mode)),
    [updateDraft]
  );
  const setGateMode = useCallback(
    (mode: TuttiModeOrchestratorGateMode) =>
      updateDraft((draft) => setOrchestratorGateMode(draft, mode)),
    [updateDraft]
  );
  const setRoleTargetOverride = useCallback(
    (patch: Partial<TuttiModeOrchestratorAssignment>) => {
      setState((current) => {
        if (current.scopeKey !== scopeKey) return current;
        const agentTargetId =
          patch.agentTargetId?.trim() ?? current.overrideAgentTargetId;
        if (!agentTargetId) {
          return {
            ...current,
            overrideAgentTargetId: "",
            overrideModel: "",
            overrideReasoningEffort: ""
          };
        }
        const targetChanged =
          agentTargetId !== current.overrideAgentTargetId;
        return {
          ...current,
          overrideAgentTargetId: agentTargetId,
          overrideModel: targetChanged
            ? (patch.model?.trim() ?? "")
            : (patch.model?.trim() ?? current.overrideModel),
          overrideReasoningEffort: targetChanged
            ? (patch.reasoningEffort?.trim() ?? "")
            : (patch.reasoningEffort?.trim() ??
              current.overrideReasoningEffort)
        };
      });
    },
    [scopeKey]
  );

  const setMaxLoopRounds = useCallback(
    (rounds: number) =>
      updateDraft((draft) => ({ ...draft, maxLoopRounds: rounds })),
    [updateDraft]
  );

  const visible = state.scopeKey === scopeKey ? state : emptyState(scopeKey);
  const dirty = Boolean(
    visible.draft &&
      visible.savedProfile &&
      !orchestratorProfilesEqual(visible.draft, visible.savedProfile)
  );
  const validationError = visible.draft
    ? validateOrchestratorDraft(visible.draft)
    : null;
  const canSave = Boolean(
    visible.draft && dirty && !validationError && !visible.saving
  );

  const save = useCallback(async (): Promise<void> => {
    const orchestrator = runtime?.orchestrator;
    const draft = visible.draft;
    if (!orchestrator || !draft || visible.scopeKey !== scopeKey) return;
    if (validateOrchestratorDraft(draft)) return;
    setState((current) =>
      current.scopeKey === scopeKey
        ? { ...current, saveError: null, saving: true }
        : current
    );
    try {
      const profile = await orchestrator.putProfile({
        workspaceId,
        profile: draft
      });
      if (activeScopeRef.current !== scopeKey) return;
      setState((current) =>
        current.scopeKey === scopeKey
          ? {
              ...current,
              draft: cloneOrchestratorProfile(profile),
              saveError: null,
              saving: false,
              savedProfile: profile,
              savedVersion: current.savedVersion + 1
            }
          : current
      );
    } catch (error) {
      if (activeScopeRef.current !== scopeKey) return;
      setState((current) =>
        current.scopeKey === scopeKey
          ? { ...current, saveError: error, saving: false }
          : current
      );
    }
  }, [runtime, scopeKey, visible.draft, visible.scopeKey, workspaceId]);

  const decide = useCallback(
    async (decision: TuttiModeLoopDecision): Promise<void> => {
      const orchestrator = runtime?.orchestrator;
      const loopState = visible.loopState;
      if (
        !orchestrator ||
        !issueId ||
        !loopState ||
        !loopState.pendingGate ||
        !loopState.checkpointId ||
        loopState.graphRevision < 1
      ) {
        return;
      }
      setState((current) =>
        current.scopeKey === scopeKey
          ? { ...current, deciding: true, decisionError: null }
          : current
      );
      try {
        const outcome = await orchestrator.decideLoop({
          workspaceId,
          issueId,
          checkpointId: loopState.checkpointId,
          expectedGraphRevision: loopState.graphRevision,
          decision,
          requestId: newRequestId(),
          roleTargetOverride: visible.overrideAgentTargetId
            ? {
                agentTargetId: visible.overrideAgentTargetId,
                model: visible.overrideModel,
                reasoningEffort: visible.overrideReasoningEffort
              }
            : null
        });
        const nextState = await orchestrator.getLoopState({
          workspaceId,
          issueId
        });
        if (activeScopeRef.current !== scopeKey) return;
        setState((current) =>
          current.scopeKey === scopeKey
            ? {
                ...current,
                deciding: false,
                decisionError: null,
                dispatchError: outcome.dispatchError,
                dispatchStatus: outcome.dispatchStatus,
                loopState: nextState,
                overrideAgentTargetId: "",
                overrideModel: "",
                overrideReasoningEffort: ""
              }
            : current
        );
      } catch (error) {
        if (activeScopeRef.current !== scopeKey) return;
        setState((current) =>
          current.scopeKey === scopeKey
            ? { ...current, deciding: false, decisionError: error }
            : current
        );
      }
    },
    [
      issueId,
      runtime,
      scopeKey,
      visible.loopState,
      visible.overrideAgentTargetId,
      visible.overrideModel,
      visible.overrideReasoningEffort,
      workspaceId
    ]
  );

  return useMemo(
    () => ({
      canSave,
      decide,
      deciding: visible.deciding,
      decisionError: visible.decisionError,
      dispatchError: visible.dispatchError,
      dispatchStatus: visible.dispatchStatus,
      dirty,
      draft: visible.draft,
      loading: visible.loading,
      loopState: visible.loopState,
      reload,
      save,
      saveError: visible.saveError,
      savedVersion: visible.savedVersion,
      saving: visible.saving,
      setExecutionMode,
      setGateMode,
      setMaxLoopRounds,
      setRoleTargetOverride,
      updateRole,
      overrideAgentTargetId: visible.overrideAgentTargetId,
      overrideModel: visible.overrideModel,
      overrideReasoningEffort: visible.overrideReasoningEffort,
      validationError
    }),
    [
      canSave,
      decide,
      dirty,
      reload,
      save,
      setExecutionMode,
      setGateMode,
      setMaxLoopRounds,
      setRoleTargetOverride,
      updateRole,
      validationError,
      visible.deciding,
      visible.decisionError,
      visible.draft,
      visible.dispatchError,
      visible.dispatchStatus,
      visible.loading,
      visible.loopState,
      visible.savedVersion,
      visible.saveError,
      visible.saving,
      visible.overrideAgentTargetId,
      visible.overrideModel,
      visible.overrideReasoningEffort
    ]
  );
}
