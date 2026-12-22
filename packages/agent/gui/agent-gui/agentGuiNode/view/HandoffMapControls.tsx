import {
  useRef,
  useState,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
  type CSSProperties
} from "react";
import { ListTree, Network, Pencil, X } from "lucide-react";
import { translate } from "../../../i18n";

type Member = {
  agentSessionId: string;
  shortName?: string;
  task?: string;
  label: string;
};
type Edit = {
  ids: string[];
  field: "shortName" | "task";
  value: string;
  failed?: boolean;
};
export type MapControls = {
  selected?: Set<string>;
  pick: (id: string, event: MouseEvent) => boolean;
  actions: (id: string, name: string, deleteButton: ReactNode) => ReactNode;
};
type Point = { x: number; y: number };
function bounds(from: Point, to: Point) {
  return {
    left: Math.min(from.x, to.x),
    top: Math.min(from.y, to.y),
    width: Math.abs(from.x - to.x),
    height: Math.abs(from.y - to.y)
  };
}
export function HandoffMapControls({
  members,
  layout,
  save,
  close,
  renderTransfer,
  children
}: {
  members: Member[];
  layout: { columns: number; style: CSSProperties };
  save: (ids: string[], field: Edit["field"], value: string) => boolean;
  close: () => void;
  renderTransfer?: (
    ids: readonly string[],
    count: number,
    reset: () => void
  ) => ReactNode;
  children: (controls: MapControls) => ReactNode;
}) {
  const ids = members.map((m) => m.agentSessionId);
  const [outline, setOutline] = useState(false);
  const switchLayout = translate(
    outline
      ? "agentHost.agentGui.handoffShowTree"
      : "agentHost.agentGui.handoffShowList"
  );
  const [selection, setSelection] = useState<Set<string>>();
  const selected = selection && new Set(ids.filter((id) => selection.has(id)));
  const [edit, setEdit] = useState<Edit>();
  const anchor = useRef<string | undefined>(undefined);
  const drag = useRef<
    { start: Point; initial: Set<string>; pointerId: number } | undefined
  >(undefined);
  const [box, setBox] = useState<{
    rect: ReturnType<typeof bounds>;
    hits: Set<string>;
  }>();
  const suppressClick = useRef(false);
  const cancel = translate("agentHost.agentGui.handoffCancelName");
  const name = translate(
    edit?.field === "task"
      ? "agentHost.agentGui.handoffTaskName"
      : "agentHost.agentGui.handoffShortName"
  );
  function reset() {
    setSelection(undefined);
    anchor.current = undefined;
    setEdit(undefined);
  }
  function pick(id: string, e: MouseEvent) {
    if (edit) return true;
    if (!selected && !e.ctrlKey && !e.metaKey && !e.shiftKey) return false;
    const next = new Set(selected);
    const a = ids.indexOf(anchor.current ?? ""),
      b = ids.indexOf(id);
    if (e.shiftKey && a >= 0) {
      for (const key of ids.slice(Math.min(a, b), Math.max(a, b) + 1))
        next.add(key);
    } else {
      if (next.has(id)) next.delete(id);
      else next.add(id);
      anchor.current = id;
    }
    setSelection(next);
    return true;
  }
  function begin(field: Edit["field"], keys: string[]) {
    const values = members
      .filter((m) => keys.includes(m.agentSessionId))
      .map((m) => m[field] ?? "");
    setEdit({
      ids: keys,
      field,
      value: new Set(values).size === 1 ? (values[0] ?? "") : ""
    });
  }
  function apply(value: string) {
    if (!edit) return;
    if (
      edit.ids.every((id) => ids.includes(id)) &&
      save(edit.ids, edit.field, value)
    )
      reset();
    else setEdit({ ...edit, failed: true });
  }
  function hitTest(e: PointerEvent<HTMLDivElement>) {
    const gesture = drag.current;
    if (!gesture || gesture.pointerId !== e.pointerId) return;
    const rect = bounds(gesture.start, { x: e.clientX, y: e.clientY });
    if (!box && rect.width + rect.height < 5) return;
    const area = e.currentTarget.getBoundingClientRect();
    const hits = new Set(gesture.initial);
    for (const node of e.currentTarget.querySelectorAll<HTMLElement>(
      "[data-map-member]"
    )) {
      const r = node.getBoundingClientRect();
      if (
        r.left <= rect.left + rect.width &&
        r.right >= rect.left &&
        r.top <= rect.top + rect.height &&
        r.bottom >= rect.top
      )
        hits.add(node.dataset.mapMember!);
    }
    return {
      rect: { ...rect, left: rect.left - area.left, top: rect.top - area.top },
      hits
    };
  }
  function stop(e: PointerEvent<HTMLDivElement>) {
    if (drag.current?.pointerId !== e.pointerId) return;
    drag.current = undefined;
    setBox(undefined);
  }
  return (
    <div
      className="ah-map"
      data-columns={outline ? undefined : layout.columns}
      onKeyDown={(e) => {
        if (e.key === "Escape" && (edit || selected)) {
          e.stopPropagation();
          if (edit) setEdit(undefined);
          else reset();
        }
      }}
    >
      <div className="ah-map-tools">
        <div className="ah-heading">
          {translate("agentHost.agentGui.handoffMap")}
          <small>
            {selection ? selection.size + "/" : ""}
            {members.length}
          </small>
          <button
            type="button"
            aria-label={switchLayout}
            title={switchLayout}
            onClick={() => setOutline(!outline)}
          >
            {outline ? <Network /> : <ListTree />}
          </button>
          {!edit && (
            <button
              type="button"
              onClick={() => (selected ? reset() : setSelection(new Set()))}
            >
              {selected
                ? cancel
                : translate("agentHost.agentGui.handoffSelectMembers")}
            </button>
          )}
          <button
            type="button"
            aria-label={translate("agentHost.agentGui.handoffCloseMap")}
            onClick={close}
          >
            <X />
          </button>
        </div>
        {edit ? (
          <form
            className="ah-name"
            onSubmit={(e) => {
              e.preventDefault();
              if (edit.value.trim()) apply(edit.value);
            }}
          >
            <input
              autoFocus
              aria-label={name}
              placeholder={name}
              maxLength={edit.field === "task" ? 18 : 25}
              value={edit.value}
              onChange={(e) => setEdit({ ...edit, value: e.target.value })}
            />
            <button type="submit" disabled={!edit.value.trim()}>
              {translate("agentHost.agentGui.handoffSaveName")}
            </button>
            <button type="button" onClick={() => setEdit(undefined)}>
              {cancel}
            </button>
            {members.some(
              (m) => edit.ids.includes(m.agentSessionId) && m[edit.field]
            ) && (
              <>
                <button type="button" onClick={() => apply("")}>
                  {translate("agentHost.agentGui.handoffClearName")}
                </button>
                {edit.field === "task" && (
                  <small>
                    {translate("agentHost.agentGui.handoffReplaceTask")}
                  </small>
                )}
              </>
            )}
            {edit.failed && (
              <small role="alert">
                {translate("agentHost.agentGui.handoffNameError")}
              </small>
            )}
          </form>
        ) : selected ? (
          <div className="ah-name">
            {renderTransfer?.([...selected], selection!.size, reset)}
            {selected.size !== selection!.size ? (
              <span role="alert">
                {translate(
                  "agentHost.agentGui.handoffBatchSelectionUnavailable"
                )}
              </span>
            ) : null}
            <button type="button" onClick={() => setSelection(new Set(ids))}>
              {translate("agentHost.agentGui.handoffSelectAll")}
            </button>
            <button
              type="button"
              disabled={!selected.size}
              onClick={() => begin("shortName", [...selected])}
            >
              {translate("agentHost.agentGui.handoffRenameSelection")}
            </button>
            <button
              type="button"
              disabled={!selected.size}
              onClick={() => begin("task", [...selected])}
            >
              {translate("agentHost.agentGui.handoffNameSelection")}
            </button>
          </div>
        ) : null}
        {!edit && (
          <small className="ah-hint">
            {translate("agentHost.agentGui.handoffSelectHint")}
          </small>
        )}
      </div>
      <div
        className="ah-tree"
        style={outline ? layout.style : undefined}
        onPointerDown={(e) => {
          if (edit || e.button !== 0 || drag.current) return;
          suppressClick.current = false;
          const button = (e.target as Element).closest("button");
          if (
            button &&
            (!button.hasAttribute("data-map-member") ||
              e.pointerType === "touch")
          )
            return;
          (button ?? e.currentTarget).setPointerCapture(e.pointerId);
          drag.current = {
            pointerId: e.pointerId,
            start: { x: e.clientX, y: e.clientY },
            initial: new Set(e.ctrlKey || e.metaKey ? selected : undefined)
          };
        }}
        onPointerMove={(e) => {
          const preview = hitTest(e);
          if (preview) setBox(preview);
        }}
        onPointerUp={(e) => {
          // Opening the selection toolbar sooner would shift cards under the pointer.
          const result = hitTest(e);
          if (result) {
            suppressClick.current = true;
            anchor.current = undefined;
            setSelection(result.hits);
          }
          stop(e);
        }}
        onClickCapture={(e) => {
          // A captured pointer also produces a click on the starting card after drag.
          if (suppressClick.current && e.detail > 0) {
            e.stopPropagation();
            suppressClick.current = false;
          }
        }}
        onPointerCancel={stop}
        onLostPointerCapture={stop}
      >
        {/* Reattach the current session ref to reveal it in the new layout. */}
        <ul key={outline ? "list" : "tree"}>
          {children({
            selected: box?.hits ?? selected,
            pick,
            actions: (id, label, deleteButton) =>
              selected || edit ? null : (
                <div className="ah-member-actions">
                  <button
                    type="button"
                    title={translate("agentHost.agentGui.handoffRename")}
                    aria-label={
                      translate("agentHost.agentGui.handoffRename") +
                      " " +
                      label
                    }
                    onClick={() => begin("shortName", [id])}
                  >
                    <Pencil />
                  </button>
                  {deleteButton}
                </div>
              )
          })}
        </ul>
        {box && <div className="ah-marquee" style={box.rect} />}
      </div>
    </div>
  );
}
