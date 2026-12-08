import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type {
  AgentTarget,
  OrchestratorRoleProfile
} from "@tutti-os/client-tuttid-ts";
import {
  Button,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue
} from "@tutti-os/ui-system";
import { useTranslation } from "@renderer/i18n";
import type { OrchestratorTargetOptionsResult } from "../services/workspaceSettingsTypes";
import { useWorkspaceSettingsService } from "./useWorkspaceSettingsService";
import {
  workspaceSettingsInputClass,
  workspaceSettingsSelectContentClass,
  workspaceSettingsSelectTriggerClass
} from "./workspaceSettingsFieldStyles";

const INHERIT_VALUE = "__inherit__";
const READ_ONLY_VALUE = "__read_only__";
const READ_ONLY_ROLES = new Set<RoleKey>(["reviewer", "architecture_advisor"]);
const wideSelectContentClass = workspaceSettingsSelectContentClass.replace(
  "w-[var(--radix-select-trigger-width)]",
  "min-w-[var(--radix-select-trigger-width)] w-max max-w-[360px]"
);
const ROLE_LABEL_KEYS = {
  planner: "workspace.settings.agent.orchestrator.roles.planner",
  executor: "workspace.settings.agent.orchestrator.roles.executor",
  reviewer: "workspace.settings.agent.orchestrator.roles.reviewer",
  repair_planner: "workspace.settings.agent.orchestrator.roles.repair_planner",
  architecture_advisor:
    "workspace.settings.agent.orchestrator.roles.architecture_advisor"
} as const;

type RoleKey = keyof typeof ROLE_LABEL_KEYS;
const ROLE_KEYS = Object.keys(ROLE_LABEL_KEYS) as RoleKey[];

interface RoleDraft {
  agentTargetId: string;
  model: string;
  reasoningEffort: string;
  permissionModeId: string;
}

interface OrchestratorDraft {
  executionMode: "single_agent" | "multi_agent";
  gateMode: "confirm_each_transition" | "auto_until_decision_or_cap";
  maxLoopRounds: number;
  roles: Record<RoleKey, RoleDraft>;
}

function emptyRoles(): Record<RoleKey, RoleDraft> {
  return {
    planner: {
      agentTargetId: "",
      model: "",
      reasoningEffort: "",
      permissionModeId: ""
    },
    executor: {
      agentTargetId: "",
      model: "",
      reasoningEffort: "",
      permissionModeId: ""
    },
    reviewer: {
      agentTargetId: "",
      model: "",
      reasoningEffort: "",
      permissionModeId: ""
    },
    repair_planner: {
      agentTargetId: "",
      model: "",
      reasoningEffort: "",
      permissionModeId: ""
    },
    architecture_advisor: {
      agentTargetId: "",
      model: "",
      reasoningEffort: "",
      permissionModeId: ""
    }
  };
}

function draftFromProfile(profile: OrchestratorRoleProfile): OrchestratorDraft {
  const roles = emptyRoles();
  for (const key of ROLE_KEYS) {
    const raw = profile.roles?.[key];
    if (raw?.agentTargetId?.trim()) {
      roles[key] = {
        agentTargetId: raw.agentTargetId.trim(),
        model: raw.model?.trim() ?? "",
        reasoningEffort: raw.reasoningEffort?.trim() ?? "",
        permissionModeId: raw.permissionModeId?.trim() ?? ""
      };
    }
  }
  return {
    executionMode:
      profile.executionMode === "multi_agent" ? "multi_agent" : "single_agent",
    gateMode:
      profile.gateMode === "auto_until_decision_or_cap"
        ? "auto_until_decision_or_cap"
        : "confirm_each_transition",
    maxLoopRounds:
      typeof profile.maxLoopRounds === "number" && profile.maxLoopRounds >= 1
        ? profile.maxLoopRounds
        : 2,
    roles
  };
}

export function WorkspaceOrchestratorSettingsSection() {
  const { t } = useTranslation();
  const { service, state } = useWorkspaceSettingsService();
  const workspaceID = state.workspaceID;

  const [targets, setTargets] = useState<AgentTarget[]>([]);
  const [draft, setDraft] = useState<OrchestratorDraft>(() => ({
    executionMode: "single_agent",
    gateMode: "confirm_each_transition",
    maxLoopRounds: 2,
    roles: emptyRoles()
  }));
  const [optionsByTarget, setOptionsByTarget] = useState<
    Record<string, OrchestratorTargetOptionsResult>
  >({});
  const [loadingTargets, setLoadingTargets] = useState<Record<string, boolean>>(
    {}
  );
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState(false);
  const [savedNotice, setSavedNotice] = useState(false);
  const [invalidRounds, setInvalidRounds] = useState(false);
  const loadedTargetsRef = useRef(new Set<string>());

  const enabledTargets = useMemo(
    () => targets.filter((target) => target.enabled),
    [targets]
  );

  const loadTargetOptions = useCallback(
    async (target: AgentTarget | undefined) => {
      if (!workspaceID || !target) return;
      if (loadedTargetsRef.current.has(target.id)) return;
      loadedTargetsRef.current.add(target.id);
      setLoadingTargets((prev) => ({ ...prev, [target.id]: true }));
      try {
        const result = await service.getOrchestratorTargetOptions(
          workspaceID,
          target.provider,
          target.id
        );
        setOptionsByTarget((prev) => ({ ...prev, [target.id]: result }));
      } catch {
        loadedTargetsRef.current.delete(target.id);
      } finally {
        setLoadingTargets((prev) => ({ ...prev, [target.id]: false }));
      }
    },
    [service, workspaceID]
  );

  const loadAll = useCallback(async () => {
    if (!workspaceID) return;
    setLoading(true);
    setLoadError(false);
    setSavedNotice(false);
    loadedTargetsRef.current.clear();
    try {
      const [allTargets, profile] = await Promise.all([
        service.listAgentTargets(),
        service.getOrchestratorRoleProfile(workspaceID)
      ]);
      setTargets(allTargets);
      const nextDraft = draftFromProfile(profile);
      setDraft(nextDraft);
      const targetMap = new Map(allTargets.map((item) => [item.id, item]));
      for (const target of allTargets) {
        if (target.enabled) {
          void loadTargetOptions(target);
        }
      }
      for (const role of ROLE_KEYS) {
        const assignedID = nextDraft.roles[role].agentTargetId;
        if (assignedID) {
          void loadTargetOptions(targetMap.get(assignedID));
        }
      }
    } catch {
      setLoadError(true);
    } finally {
      setLoading(false);
    }
  }, [loadTargetOptions, service, workspaceID]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const updateRole = (role: RoleKey, patch: Partial<RoleDraft>) => {
    setSavedNotice(false);
    setSaveError(false);
    setDraft((prev) => {
      const current = prev.roles[role];
      const nextTarget =
        patch.agentTargetId !== undefined
          ? patch.agentTargetId
          : current.agentTargetId;
      const targetChanged = nextTarget !== current.agentTargetId;
      return {
        ...prev,
        roles: {
          ...prev.roles,
          [role]: {
            agentTargetId: nextTarget,
            model: targetChanged ? "" : (patch.model ?? current.model),
            reasoningEffort: targetChanged
              ? ""
              : (patch.reasoningEffort ?? current.reasoningEffort),
            permissionModeId: targetChanged
              ? ""
              : (patch.permissionModeId ?? current.permissionModeId)
          }
        }
      };
    });
    if (patch.agentTargetId) {
      const target = targets.find((item) => item.id === patch.agentTargetId);
      void loadTargetOptions(target);
    }
  };

  const handleSave = async () => {
    if (!workspaceID) return;
    if (
      !Number.isInteger(draft.maxLoopRounds) ||
      draft.maxLoopRounds < 1 ||
      draft.maxLoopRounds > 10
    ) {
      setInvalidRounds(true);
      return;
    }
    setInvalidRounds(false);
    setSaving(true);
    setSaveError(false);
    setSavedNotice(false);
    try {
      const roles: Record<
        string,
        {
          agentTargetId: string;
          model?: string;
          reasoningEffort?: string;
          permissionModeId?: string;
        }
      > = {};
      for (const key of ROLE_KEYS) {
        const assignment = draft.roles[key];
        roles[key] = assignment.agentTargetId
          ? {
              agentTargetId: assignment.agentTargetId,
              ...(assignment.model ? { model: assignment.model } : {}),
              ...(assignment.reasoningEffort
                ? { reasoningEffort: assignment.reasoningEffort }
                : {}),
              ...(!READ_ONLY_ROLES.has(key) && assignment.permissionModeId
                ? { permissionModeId: assignment.permissionModeId }
                : {})
            }
          : { agentTargetId: "" };
      }
      const updated = await service.putOrchestratorRoleProfile(workspaceID, {
        executionMode: draft.executionMode,
        gateMode: draft.gateMode,
        maxLoopRounds: draft.maxLoopRounds,
        roles
      });
      setDraft(draftFromProfile(updated));
      setSavedNotice(true);
    } catch {
      setSaveError(true);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex w-full flex-col gap-4">
      <div className="flex w-full items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1.5">
          <strong className="text-[13px] font-semibold text-[var(--text-primary)]">
            {t("workspace.settings.agent.orchestrator.title")}
          </strong>
          <p className="m-0 text-[13px] leading-[1.35] text-[var(--text-secondary)]">
            {t("workspace.settings.agent.orchestrator.description")}
          </p>
        </div>
        <Button
          className="shrink-0"
          disabled={loading || saving || !workspaceID}
          size="sm"
          type="button"
          onClick={() => {
            void handleSave();
          }}
        >
          {saving
            ? t("workspace.settings.agent.orchestrator.saving")
            : t("workspace.settings.agent.orchestrator.save")}
        </Button>
      </div>

      {loadError ? (
        <div className="flex items-center justify-between gap-3 rounded-[8px] border border-[var(--border-1)] bg-[var(--transparency-block)] p-3">
          <p className="m-0 text-[12px] text-[var(--state-danger)]">
            {t("workspace.settings.agent.orchestrator.loadFailed")}
          </p>
          <Button
            size="sm"
            type="button"
            variant="ghost"
            onClick={() => {
              void loadAll();
            }}
          >
            {t("workspace.settings.agent.orchestrator.retry")}
          </Button>
        </div>
      ) : null}

      <div className="grid grid-cols-1 gap-3 rounded-[10px] border border-[var(--border-1)] bg-[var(--transparency-block)] p-3.5 sm:grid-cols-2">
        <label className="flex flex-col gap-1.5">
          <span className="text-[12px] font-medium text-[var(--text-secondary)]">
            {t("workspace.settings.agent.orchestrator.executionMode")}
          </span>
          <Select
            value={draft.executionMode}
            onValueChange={(value) => {
              setSavedNotice(false);
              setDraft((prev) => ({
                ...prev,
                executionMode:
                  value === "multi_agent" ? "multi_agent" : "single_agent"
              }));
            }}
          >
            <SelectTrigger className={workspaceSettingsSelectTriggerClass}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent
              className={workspaceSettingsSelectContentClass}
              style={{ zIndex: "calc(var(--z-panel-popover) + 1)" }}
            >
              <SelectItem value="single_agent">
                {t("workspace.settings.agent.orchestrator.executionSingle")}
              </SelectItem>
              <SelectItem value="multi_agent">
                {t("workspace.settings.agent.orchestrator.executionMulti")}
              </SelectItem>
            </SelectContent>
          </Select>
        </label>

        <label className="flex flex-col gap-1.5">
          <span className="text-[12px] font-medium text-[var(--text-secondary)]">
            {t("workspace.settings.agent.orchestrator.maxLoopRounds")}
          </span>
          <Input
            className={workspaceSettingsInputClass}
            max={10}
            min={1}
            type="number"
            value={String(draft.maxLoopRounds)}
            onChange={(event) => {
              setSavedNotice(false);
              setInvalidRounds(false);
              const parsed = Number.parseInt(event.target.value, 10);
              setDraft((prev) => ({
                ...prev,
                maxLoopRounds: Number.isNaN(parsed) ? 0 : parsed
              }));
            }}
          />
        </label>
      </div>

      <div className="flex flex-col gap-2.5">
        {ROLE_KEYS.map((role) => {
          const assignment = draft.roles[role];
          const roleLabel = t(ROLE_LABEL_KEYS[role]);
          const options = assignment.agentTargetId
            ? optionsByTarget[assignment.agentTargetId]
            : undefined;
          const isTargetLoading = Boolean(
            assignment.agentTargetId && loadingTargets[assignment.agentTargetId]
          );
          const models = options?.models ?? [];
          const efforts =
            (assignment.model &&
            options?.reasoningOptionsByModel?.[assignment.model]?.length
              ? options.reasoningOptionsByModel[assignment.model]
              : options?.reasoningEfforts) ?? [];
          const permissionModes = options?.permissionModes ?? [];
          const isReadOnlyRole = READ_ONLY_ROLES.has(role);
          const selectedModelLabel =
            models.find((item) => item.value === assignment.model)?.label ??
            assignment.model;
          return (
            <div
              key={role}
              className="grid grid-cols-1 items-end gap-2.5 rounded-[10px] border border-[var(--border-1)] bg-[var(--transparency-block)] p-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_minmax(0,0.85fr)_minmax(0,0.95fr)]"
            >
              <div className="flex flex-col gap-1.5">
                <span className="text-[12px] font-medium text-[var(--text-primary)]">
                  {roleLabel}
                </span>
                <Select
                  value={assignment.agentTargetId || INHERIT_VALUE}
                  onValueChange={(value) =>
                    updateRole(role, {
                      agentTargetId: value === INHERIT_VALUE ? "" : value
                    })
                  }
                >
                  <SelectTrigger
                    aria-label={roleLabel}
                    className={workspaceSettingsSelectTriggerClass}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent
                    className={workspaceSettingsSelectContentClass}
                    style={{ zIndex: "calc(var(--z-panel-popover) + 1)" }}
                  >
                    <SelectItem value={INHERIT_VALUE}>
                      {t("workspace.settings.agent.orchestrator.inherit")}
                    </SelectItem>
                    {enabledTargets.map((target) => (
                      <SelectItem key={target.id} value={target.id}>
                        {target.name || target.id}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-[12px] text-[var(--text-secondary)]">
                  {t("workspace.settings.agent.orchestrator.model")}
                  {isTargetLoading ? " …" : ""}
                </span>
                <Select
                  disabled={!assignment.agentTargetId}
                  value={assignment.model || INHERIT_VALUE}
                  onValueChange={(value) =>
                    updateRole(role, {
                      model: value === INHERIT_VALUE ? "" : value
                    })
                  }
                >
                  <SelectTrigger
                    className={workspaceSettingsSelectTriggerClass}
                    title={selectedModelLabel || undefined}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent
                    className={wideSelectContentClass}
                    style={{ zIndex: "calc(var(--z-panel-popover) + 1)" }}
                  >
                    <SelectItem value={INHERIT_VALUE}>
                      {t("workspace.settings.agent.orchestrator.inherit")}
                    </SelectItem>
                    {models.map((item) => (
                      <SelectItem
                        key={item.value}
                        title={item.label}
                        value={item.value}
                      >
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-[12px] text-[var(--text-secondary)]">
                  {t("workspace.settings.agent.orchestrator.reasoningEffort")}
                  {isTargetLoading ? " …" : ""}
                </span>
                <Select
                  disabled={!assignment.agentTargetId}
                  value={assignment.reasoningEffort || INHERIT_VALUE}
                  onValueChange={(value) =>
                    updateRole(role, {
                      reasoningEffort: value === INHERIT_VALUE ? "" : value
                    })
                  }
                >
                  <SelectTrigger
                    className={workspaceSettingsSelectTriggerClass}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent
                    className={workspaceSettingsSelectContentClass}
                    style={{ zIndex: "calc(var(--z-panel-popover) + 1)" }}
                  >
                    <SelectItem value={INHERIT_VALUE}>
                      {t("workspace.settings.agent.orchestrator.inherit")}
                    </SelectItem>
                    {efforts.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {item.label}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-[12px] text-[var(--text-secondary)]">
                  {t("workspace.settings.agent.orchestrator.permissionMode")}
                  {isTargetLoading && !isReadOnlyRole ? " …" : ""}
                </span>
                <Select
                  disabled={!assignment.agentTargetId || isReadOnlyRole}
                  value={
                    isReadOnlyRole
                      ? READ_ONLY_VALUE
                      : assignment.permissionModeId || INHERIT_VALUE
                  }
                  onValueChange={(value) =>
                    updateRole(role, {
                      permissionModeId: value === INHERIT_VALUE ? "" : value
                    })
                  }
                >
                  <SelectTrigger
                    className={workspaceSettingsSelectTriggerClass}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent
                    className={wideSelectContentClass}
                    style={{ zIndex: "calc(var(--z-panel-popover) + 1)" }}
                  >
                    {isReadOnlyRole ? (
                      <SelectItem value={READ_ONLY_VALUE}>
                        {t(
                          "workspace.settings.agent.orchestrator.readOnlyEnforced"
                        )}
                      </SelectItem>
                    ) : (
                      <>
                        <SelectItem value={INHERIT_VALUE}>
                          {t("workspace.settings.agent.orchestrator.inherit")}
                        </SelectItem>
                        {permissionModes.map((item) => (
                          <SelectItem key={item.value} value={item.value}>
                            {item.label}
                          </SelectItem>
                        ))}
                      </>
                    )}
                  </SelectContent>
                </Select>
              </div>
            </div>
          );
        })}
      </div>

      {invalidRounds ? (
        <p className="m-0 text-[12px] text-[var(--state-danger)]">
          {t("workspace.settings.agent.orchestrator.invalidRounds")}
        </p>
      ) : saveError ? (
        <p className="m-0 text-[12px] text-[var(--state-danger)]">
          {t("workspace.settings.agent.orchestrator.saveFailed")}
        </p>
      ) : savedNotice ? (
        <p className="m-0 text-[12px] text-[var(--state-success)]">
          {t("workspace.settings.agent.orchestrator.saved")}
        </p>
      ) : null}
    </div>
  );
}
