import { useState } from "react";
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  RefreshIcon,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger
} from "@tutti-os/ui-system";
import { translate } from "../../../i18n/index";
import {
  roleChoices,
  sessionRoles,
  type RoleBinding,
  type SessionOrchestrator,
  type SessionRole
} from "../model/sessionOrchestrator";
import type { OrchestratorController } from "./useSessionOrchestrator";

type Choices = ReturnType<typeof roleChoices>;
type Row = { binding: RoleBinding; choices?: Choices; failed?: boolean };
type Rows = Record<SessionRole, Row>;

type Editor = {
  key: string;
  rows: Rows;
  catalogs: Map<string, ReturnType<OrchestratorController["load"]>>;
};

// Only share in-flight requests. Reopening, refreshing or switching back to
// an Agent must use the same fresh-catalog read as the normal model picker.
export function useOrchestratorEditor(
  controller: OrchestratorController | null
) {
  const [editor, setEditor] = useState<Editor | null>(null);
  const [storageError, setStorageError] = useState(false);
  function load(catalogs: Editor["catalogs"], role: SessionRole, row: Row) {
    if (!controller || row.choices) return;
    const { agentTargetId, model, reasoningEffort } = row.binding;
    const target = controller.targets.get(agentTargetId);
    function settle(next: Row) {
      setEditor((state) =>
        state?.rows[role] === row
          ? { ...state, rows: { ...state.rows, [role]: next } }
          : state
      );
    }
    if (!target) {
      settle({ ...row, failed: true });
      return;
    }
    const key = JSON.stringify([agentTargetId, model]);
    let result = catalogs.get(key);
    if (!result) {
      result = controller
        .load(target, model)
        .finally(() => catalogs.delete(key));
      catalogs.set(key, result);
    }
    result.then(
      (options) => {
        const choices = roleChoices(options, model);
        settle({
          choices,
          binding: {
            agentTargetId,
            model: choices.model,
            reasoningEffort: reasoningEffort || choices.defaultEffort
          }
        });
      },
      () => {
        settle({ ...row, failed: true });
      }
    );
  }
  function reload(profile: SessionOrchestrator) {
    if (!controller) return;
    const rows: Rows = {
      planner: { binding: profile.planner },
      executor: { binding: profile.executor },
      reviewer: { binding: profile.reviewer }
    };
    const catalogs: Editor["catalogs"] = new Map();
    setEditor({ key: controller.key, rows, catalogs });
    setStorageError(false);
    for (const role of sessionRoles) load(catalogs, role, rows[role]);
  }
  function update(role: SessionRole, row: Row) {
    if (!editor) return;
    setEditor((state) =>
      state ? { ...state, rows: { ...state.rows, [role]: row } } : state
    );
    load(editor.catalogs, role, row);
  }
  const configure = () => {
    if (controller) reload(controller.preset());
  };
  if (!controller || !editor || editor.key !== controller.key)
    return { configure, dialog: null };
  const { rows } = editor;
  const close = () => setEditor(null);
  const t = translate;
  const roleNames = {
    planner: t("agentHost.agentGui.sessionOrchestrator.planner"),
    executor: t("agentHost.agentGui.sessionOrchestrator.executor"),
    reviewer: t("agentHost.agentGui.sessionOrchestrator.reviewer")
  };
  const agentLabel = t("agentHost.agentGui.sessionOrchestrator.agent");
  const modelLabel = t("agentHost.agentGui.modelLabel");
  const effortLabel = t("agentHost.agentGui.reasoningLabel");
  const defaultLabel = t("agentHost.agentGui.sessionOrchestrator.default");
  const loading = t("agentHost.agentGui.sessionOrchestrator.loading");
  const invalid = t("agentHost.agentGui.sessionOrchestrator.invalid");
  const targets = Array.from(controller.targets, ([value, target]) => ({
    value,
    label: target.label
  }));
  const draft = {
    planner: rows.planner.binding,
    executor: rows.executor.binding,
    reviewer: rows.reviewer.binding
  };
  const loadingCatalog = sessionRoles.some(
    (role) => !rows[role].choices && !rows[role].failed
  );
  const loadFailed = sessionRoles.some((role) => rows[role].failed);
  const ready = sessionRoles.every((role) => {
    const { choices, binding } = rows[role];
    return (
      controller.targets.has(binding.agentTargetId) &&
      choices &&
      (!binding.model ||
        choices.models.some((item) => item.value === binding.model)) &&
      (!binding.reasoningEffort ||
        choices.efforts.some((item) => item.value === binding.reasoningEffort))
    );
  });
  const save = () => {
    if (!ready) return;
    if (controller.select(draft)) close();
    else setStorageError(true);
  };
  const dialog = (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent
        className="max-h-[90vh] overflow-auto sm:max-w-[760px]"
        onKeyDown={(event) => event.stopPropagation()}
      >
        <DialogHeader>
          <DialogTitle>
            {t("agentHost.agentGui.sessionOrchestrator.name")}
          </DialogTitle>
          <DialogDescription>
            {t("agentHost.agentGui.sessionOrchestrator.hint")}
          </DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-[auto_minmax(0,1fr)_minmax(0,1.4fr)_minmax(0,0.75fr)] items-center gap-x-3 gap-y-4 text-[13px]">
          <div />
          {[agentLabel, modelLabel, effortLabel].map((label) => (
            <span key={label} className="text-[var(--text-tertiary)]">
              {label}
            </span>
          ))}
          {sessionRoles.map((role) => {
            const row = rows[role];
            const { binding, choices } = row;
            const placeholder = row.failed
              ? invalid
              : choices
                ? defaultLabel
                : loading;
            const label = roleNames[role];
            return (
              <div key={role} className="contents">
                <span className="font-medium">{label}</span>
                <RoleSelect
                  label={label + " " + agentLabel}
                  options={targets}
                  value={binding.agentTargetId}
                  placeholder={invalid}
                  onChange={(agentTargetId) =>
                    update(role, {
                      binding:
                        agentTargetId === controller.targetId
                          ? controller.defaults[role]
                          : { agentTargetId, model: "", reasoningEffort: "" }
                    })
                  }
                />
                <RoleSelect
                  label={label + " " + modelLabel}
                  options={choices?.models ?? []}
                  value={binding.model}
                  placeholder={placeholder}
                  onChange={(model) =>
                    update(role, {
                      binding: { ...binding, model, reasoningEffort: "" }
                    })
                  }
                />
                <RoleSelect
                  label={label + " " + effortLabel}
                  options={choices?.efforts ?? []}
                  value={binding.reasoningEffort}
                  placeholder={placeholder}
                  onChange={(reasoningEffort) =>
                    update(role, {
                      ...row,
                      binding: { ...binding, reasoningEffort }
                    })
                  }
                />
              </div>
            );
          })}
        </div>
        {storageError ? (
          <div role="alert">
            {t("agentHost.agentGui.sessionOrchestrator.storageError")}
          </div>
        ) : null}
        {!ready && !loadingCatalog ? (
          <div role="alert" className="text-[13px] text-[var(--state-danger)]">
            {loadFailed
              ? t("agentHost.agentGui.sessionOrchestrator.refreshFailed")
              : invalid}
          </div>
        ) : null}
        <DialogFooter>
          <Button
            type="button"
            variant="ghost"
            size="dialog"
            disabled={loadingCatalog}
            aria-busy={loadingCatalog}
            onClick={() => reload(draft)}
          >
            <RefreshIcon
              aria-hidden
              className={loadingCatalog ? "size-3.5 animate-spin" : "size-3.5"}
            />
            {t("agentHost.agentGui.sessionOrchestrator.refresh")}
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="dialog"
            className="mr-auto"
            onClick={() => reload(controller.defaults)}
          >
            {t("agentHost.agentGui.sessionOrchestrator.reset")}
          </Button>
          <Button type="button" variant="ghost" size="dialog" onClick={close}>
            {t("agentHost.agentGui.sessionOrchestrator.cancel")}
          </Button>
          <Button type="button" size="dialog" disabled={!ready} onClick={save}>
            {t("agentHost.agentGui.sessionOrchestrator.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
  return { configure, dialog };
}

function RoleSelect({
  label,
  options,
  value,
  placeholder,
  onChange
}: {
  label: string;
  options: { value: string; label: string }[];
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
}) {
  const selected = options.find((item) => item.value === value);
  const text = selected?.label || selected?.value || value || placeholder;
  return (
    <Select value={value} onValueChange={onChange} disabled={!options.length}>
      <SelectTrigger
        className="w-full min-w-0 aria-invalid:border-[var(--state-danger)]"
        aria-invalid={!!value && !selected && options.length > 0}
        aria-label={label}
        title={text}
      >
        <span className="truncate">{text}</span>
      </SelectTrigger>
      <SelectContent
        align="start"
        className="max-h-[min(360px,50vh)]"
        style={{ zIndex: "var(--z-dialog-popover)" }}
      >
        {options.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label || item.value}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
