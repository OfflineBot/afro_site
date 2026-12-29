import { api, type Submission } from "../lib/api";
import { format } from "../lib/format";
import { useAction } from "../lib/useAction";
import type { Data } from "../lib/useData";

export default function ApprovePanel({ data }: { data: Data }) {
  const { run, error } = useAction(data.reload);

  return (
    <>
      <div className="card">
        <div className="card-head">
          <h2>Pending</h2>
          <span className="muted">{data.submissions.length} waiting</span>
          <span className="filter-spacer" />
          {data.submissions.length > 1 && (
            <button
              className="btn"
              onClick={() =>
                run(async () => {
                  for (const s of data.submissions) await api.approve(s.id);
                })
              }
            >
              Approve all
            </button>
          )}
        </div>
        {error && <p className="error">{error}</p>}
        {data.submissions.length === 0 && <div className="empty">nothing to approve</div>}
      </div>

      <div className="tables">
        {data.submissions.map((s) => (
          <SubmissionCard key={s.id} submission={s} data={data} run={run} />
        ))}
      </div>
    </>
  );
}

function SubmissionCard({
  submission,
  data,
  run,
}: {
  submission: Submission;
  data: Data;
  run: (action: () => Promise<unknown>) => void;
}) {
  const existing = data.models.find((m) => m.name === submission.model);
  const groupExists = data.groups.some((g) => g.name === submission.group);
  const entries = data.tasks
    .filter((t) => t.name in submission.scores)
    .map((t) => ({
      task: t.name,
      old: existing ? data.cell(existing.id, t.id)?.value ?? null : null,
      next: submission.scores[t.name],
    }));
  const unknown = Object.keys(submission.scores).filter((name) => !data.tasks.some((t) => t.name === name));

  return (
    <section className="card table-card">
      <div className="card-head">
        <h2>{submission.model}</h2>
        <span className={existing ? "badge" : "badge on"}>{existing ? "update" : "new"}</span>
      </div>
      <div className="row subtitle-row">
        <span className="muted">
          {submission.group}
          {!groupExists && " (new group)"}
        </span>
        <span className="muted submitted">{new Date(submission.created_at).toLocaleString()}</span>
      </div>
      {submission.note && <p className="muted note">{submission.note}</p>}

      {entries.length > 0 && (
        <table className="score-table">
          <thead>
            <tr>
              <th>Task</th>
              {existing && <th className="num">Now</th>}
              <th className="num">New</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.task}>
                <td className="task-name">{e.task}</td>
                {existing && <td className="num muted">{e.old === null ? "—" : format(e.old)}</td>}
                <td className="num">{format(e.next)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {unknown.length > 0 && <p className="error">unknown task: {unknown.join(", ")}</p>}

      <div className="row submission-actions">
        <button className="btn btn-primary" onClick={() => run(() => api.approve(submission.id))}>
          Approve
        </button>
        <button className="btn" onClick={() => run(() => api.reject(submission.id))}>
          Reject
        </button>
      </div>
    </section>
  );
}
