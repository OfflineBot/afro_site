import { useState } from "react";
import { api, type Group, type Model, type Task } from "../lib/api";
import type { Bucket } from "../lib/buckets";
import { format } from "../lib/format";
import { moved, useAction } from "../lib/useAction";
import type { Data } from "../lib/useData";
import DeleteButton from "./DeleteButton";
import { AddForm, ScoreCell, TextCell } from "./fields";

type Props = {
  data: Data;
  buckets: Bucket[];
  admin: boolean;
  colorOf: (modelId: number) => string;
};

export default function ScoreTables({ data, buckets, admin, colorOf }: Props) {
  const { run, error } = useAction(data.reload);
  const [collapsed, setCollapsed] = useState<ReadonlySet<number>>(new Set());
  const groups = buckets.filter((b) => b.group);

  const toggle = (id: number) =>
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (!next.delete(id)) next.add(id);
      return next;
    });

  const moveGroup = (index: number, to: number) =>
    run(() => api.reorderGroups(moved(groups, index, to).map((b) => b.id)));

  return (
    <>
      {admin && (
        <div className="card add-card">
          <div className="add-col">
            <h2>New group</h2>
            <AddForm placeholder="e.g. Qwen3.5 4B" onAdd={(name) => run(() => api.createGroup(name))} />
          </div>
          <div className="add-col">
            <h2>New model</h2>
            <NewModel groups={data.groups} onAdd={(name, groupId) => run(() => api.createModel(name, groupId))} />
          </div>
        </div>
      )}

      {error && <p className="error">{error}</p>}

      {buckets.length === 0 && (
        <div className="card">
          <div className="empty">no models yet</div>
        </div>
      )}

      {buckets.map((bucket) => {
        const index = groups.indexOf(bucket);
        const open = !collapsed.has(bucket.id);
        return (
          <section className="group" key={bucket.id}>
            <div className="group-head">
              <button className="btn-ghost caret-btn" aria-expanded={open} onClick={() => toggle(bucket.id)}>
                {open ? "▾" : "▸"}
              </button>
              {admin && bucket.group ? (
                <TextCell
                  className="title-input group-title"
                  value={bucket.name}
                  onSave={(name) => run(() => api.renameGroup(bucket.id, name))}
                />
              ) : (
                <h2 className={bucket.group ? undefined : "muted"}>{bucket.name}</h2>
              )}
              <span className="muted group-count">
                {bucket.models.length} {bucket.models.length === 1 ? "model" : "models"}
              </span>
              {admin && bucket.group && (
                <span className="card-actions">
                  <button
                    className="btn-ghost"
                    title="Move up"
                    disabled={index <= 0}
                    onClick={() => moveGroup(index, index - 1)}
                  >
                    ↑
                  </button>
                  <button
                    className="btn-ghost"
                    title="Move down"
                    disabled={index === groups.length - 1}
                    onClick={() => moveGroup(index, index + 1)}
                  >
                    ↓
                  </button>
                  <DeleteButton
                    what={`group ${bucket.name}`}
                    detail="Its models stay and become ungrouped."
                    onDelete={(pw) => api.deleteGroup(bucket.id, pw).then(data.reload)}
                  />
                </span>
              )}
            </div>
            {open &&
              (bucket.models.length === 0 ? (
                <p className="muted group-empty">empty</p>
              ) : (
                <div className="tables">
                  {bucket.models.map((model, i) => (
                    <ModelTable
                      key={model.id}
                      model={model}
                      data={data}
                      tasks={data.tasks}
                      groups={data.groups}
                      admin={admin}
                      color={colorOf(model.id)}
                      onMoveUp={i === 0 ? undefined : () => run(() => api.reorderModels(moved(bucket.models, i, i - 1).map((m) => m.id)))}
                      onMoveDown={
                        i === bucket.models.length - 1
                          ? undefined
                          : () => run(() => api.reorderModels(moved(bucket.models, i, i + 1).map((m) => m.id)))
                      }
                      run={run}
                    />
                  ))}
                </div>
              ))}
          </section>
        );
      })}
    </>
  );
}

function NewModel({
  groups,
  onAdd,
}: {
  groups: Group[];
  onAdd: (name: string, groupId: number | null) => void;
}) {
  const [name, setName] = useState("");
  const [groupId, setGroupId] = useState<string>("");
  return (
    <form
      className="row"
      onSubmit={(event) => {
        event.preventDefault();
        if (!name.trim()) return;
        onAdd(name.trim(), groupId === "" ? null : Number(groupId));
        setName("");
      }}
    >
      <input
        className="grow"
        autoComplete="off"
        value={name}
        placeholder="Name"
        onChange={(e) => setName(e.target.value)}
      />
      <select value={groupId} onChange={(e) => setGroupId(e.target.value)}>
        <option value="">ungrouped</option>
        {groups.map((g) => (
          <option key={g.id} value={g.id}>
            {g.name}
          </option>
        ))}
      </select>
      <button className="btn btn-primary" type="submit">
        Add
      </button>
    </form>
  );
}

type TableProps = {
  model: Model;
  data: Data;
  tasks: Task[];
  groups: Group[];
  admin: boolean;
  color: string;
  onMoveUp?: () => void;
  onMoveDown?: () => void;
  run: (action: () => Promise<unknown>) => void;
};

function ModelTable({ model, data, tasks, groups, admin, color, onMoveUp, onMoveDown, run }: TableProps) {
  const save = (taskId: number, value: number | null, computed: boolean) =>
    run(() => api.setScore({ model_id: model.id, task_id: taskId, value, computed }));
  const update = (patch: Partial<Model>) => run(() => api.updateModel({ ...model, ...patch }));

  const scored = tasks.filter((t) => data.cell(model.id, t.id)?.value != null).length;
  const pending = tasks.filter((t) => {
    const cell = data.cell(model.id, t.id);
    return cell?.computed && cell.value == null;
  }).length;

  return (
    <section className="card table-card" style={{ borderTopColor: color }}>
      <div className="card-head">
        {admin ? (
          <TextCell className="title-input" value={model.name} onSave={(name) => update({ name })} />
        ) : (
          <h2>{model.name}</h2>
        )}
        {admin && (
          <span className="card-actions">
            <button className="btn-ghost" title="Move up" disabled={!onMoveUp} onClick={onMoveUp}>
              ↑
            </button>
            <button className="btn-ghost" title="Move down" disabled={!onMoveDown} onClick={onMoveDown}>
              ↓
            </button>
            <DeleteButton
              what={model.name}
              detail="The model and all of its scores are removed for good."
              onDelete={(pw) => api.deleteModel(model.id, pw).then(data.reload)}
            />
          </span>
        )}
      </div>

      {admin ? (
        <div className="row subtitle-row">
          <TextCell
            className="note-input"
            value={model.note}
            placeholder="note"
            onSave={(note) => update({ note })}
          />
          <select
            className="pill-select"
            title="Group"
            value={model.group_id ?? ""}
            onChange={(e) => update({ group_id: e.target.value === "" ? null : Number(e.target.value) })}
          >
            <option value="">ungrouped</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </div>
      ) : (
        model.note && <p className="muted note">{model.note}</p>
      )}

      {tasks.length === 0 ? (
        <div className="empty">no tasks yet</div>
      ) : (
        <table className="score-table">
          <thead>
            <tr>
              <th>Task</th>
              <th title="Computed, score may still be missing">Done</th>
              <th className="num">Score</th>
            </tr>
          </thead>
          <tbody>
            {tasks.map((task) => {
              const cell = data.cell(model.id, task.id);
              const hasValue = cell?.value != null;
              return (
                <tr key={task.id}>
                  <td className="task-name">{task.name}</td>
                  <td>
                    {hasValue ? (
                      <span className="done" title="scored">
                        ✓
                      </span>
                    ) : admin ? (
                      <input
                        type="checkbox"
                        autoComplete="off"
                        checked={cell?.computed ?? false}
                        title="computed, score still missing"
                        onChange={(e) => save(task.id, null, e.target.checked)}
                      />
                    ) : (
                      <span className={cell?.computed ? "done" : "muted"}>{cell?.computed ? "✓" : "–"}</span>
                    )}
                  </td>
                  <td className="num">
                    {admin ? (
                      <ScoreCell
                        value={cell?.value}
                        onSave={(value) => save(task.id, value, value !== null || (cell?.computed ?? false))}
                      />
                    ) : (
                      <span className={hasValue ? undefined : "muted"}>
                        {hasValue ? format(cell!.value!) : "—"}
                      </span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}

      {tasks.length > 0 && (
        <p className="muted table-foot">
          {scored} / {tasks.length} scored{pending > 0 ? ` · ${pending} awaiting a number` : ""}
        </p>
      )}
    </section>
  );
}
