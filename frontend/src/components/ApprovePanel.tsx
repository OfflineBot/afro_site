import { useState } from "react";
import { api, type Submission } from "../lib/api";
import { format } from "../lib/format";
import { useAction } from "../lib/useAction";
import type { Data } from "../lib/useData";

type Draft = { model: string; group: string; note: string };

const draftOf = (s: Submission): Draft => ({ model: s.model, group: s.group, note: s.note });

export default function ApprovePanel({ data }: { data: Data }) {
  const { run, error } = useAction(data.reload);
  const [drafts, setDrafts] = useState<Record<number, Draft>>({});

  const draft = (s: Submission) => drafts[s.id] ?? draftOf(s);
  const taken = (name: string) => data.models.some((m) => m.name === name.trim());
  const ready = (d: Draft) => d.model.trim() !== "" && d.group.trim() !== "" && !taken(d.model);
  const queued = (name: string) =>
    data.submissions.filter((s) => draft(s).model.trim() === name.trim()).length;
  const approvable = data.submissions.filter((s) => ready(draft(s)) && queued(draft(s).model) === 1);

  return (
    <>
      <div className="card">
        <div className="card-head">
          <h2>Pending</h2>
          <span className="muted">{data.submissions.length} waiting</span>
          <span className="filter-spacer" />
          {approvable.length > 1 && (
            <button
              className="btn"
              onClick={() =>
                run(async () => {
                  for (const s of approvable) await api.approve(s.id, draft(s));
                })
              }
            >
              Approve {approvable.length === data.submissions.length ? "all" : `${approvable.length} ready`}
            </button>
          )}
        </div>
        {error && <p className="error">{error}</p>}
        {data.submissions.length === 0 && <div className="empty">nothing to approve</div>}
      </div>

      <datalist id="group-names">
        {data.groups.map((g) => (
          <option key={g.id} value={g.name} />
        ))}
      </datalist>

      <div className="tables">
        {data.submissions.map((s) => (
          <SubmissionCard
            key={s.id}
            submission={s}
            draft={draft(s)}
            onEdit={(d) => setDrafts((prev) => ({ ...prev, [s.id]: d }))}
            taken={taken(draft(s).model)}
            queued={queued(draft(s).model)}
            ready={ready(draft(s))}
            data={data}
            run={run}
          />
        ))}
      </div>
    </>
  );
}

function SubmissionCard({
  submission,
  draft,
  onEdit,
  taken,
  queued,
  ready,
  data,
  run,
}: {
  submission: Submission;
  draft: Draft;
  onEdit: (d: Draft) => void;
  taken: boolean;
  queued: number;
  ready: boolean;
  data: Data;
  run: (action: () => Promise<unknown>) => void;
}) {
  const newGroup = draft.group.trim() !== "" && !data.groups.some((g) => g.name === draft.group.trim());
  const entries = data.tasks.filter((t) => t.name in submission.scores);
  const unknown = Object.keys(submission.scores).filter((name) => !data.tasks.some((t) => t.name === name));

  return (
    <section className="card table-card">
      <div className="card-head">
        <input
          className="title-input grow editable"
          aria-label="Model name"
          autoComplete="off"
          value={draft.model}
          onChange={(e) => onEdit({ ...draft, model: e.target.value })}
        />
        {queued > 1 && <span className="badge warn">{queued}× in queue</span>}
        {taken ? <span className="badge off">name taken</span> : <span className="badge on">new</span>}
      </div>
      <div className="row subtitle-row">
        <input
          className="note-input grow editable"
          aria-label="Group"
          list="group-names"
          autoComplete="off"
          placeholder="group"
          value={draft.group}
          onChange={(e) => onEdit({ ...draft, group: e.target.value })}
        />
        {newGroup && <span className="badge">new group</span>}
      </div>
      <input
        className="note-input submission-note editable"
        aria-label="Note"
        autoComplete="off"
        placeholder="note"
        value={draft.note}
        onChange={(e) => onEdit({ ...draft, note: e.target.value })}
      />
      <p className="muted submitted">{new Date(submission.created_at).toLocaleString()}</p>

      {entries.length > 0 && (
        <table className="score-table">
          <thead>
            <tr>
              <th>Task</th>
              <th className="num">Score</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((t) => (
              <tr key={t.id}>
                <td className="task-name">{t.name}</td>
                <td className="num">{format(submission.scores[t.name])}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {unknown.length > 0 && <p className="error">unknown task: {unknown.join(", ")}</p>}
      {taken && <p className="error">a model with this name exists: rename it to approve</p>}

      <div className="row submission-actions">
        <button
          className="btn btn-primary"
          disabled={!ready}
          onClick={() => run(() => api.approve(submission.id, draft))}
        >
          Approve
        </button>
        <button className="btn" onClick={() => run(() => api.reject(submission.id))}>
          Reject
        </button>
      </div>
    </section>
  );
}
