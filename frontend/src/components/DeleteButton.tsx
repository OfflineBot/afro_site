import { useRef, useState } from "react";

type Props = {
  what: string;
  detail?: string;
  onDelete: (password: string) => Promise<unknown>;
};

export default function DeleteButton({ what, detail, onDelete }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    try {
      await onDelete(password);
      dialog.current?.close();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <button
        className="btn-ghost danger"
        title={`Delete ${what}`}
        onClick={() => dialog.current?.showModal()}
      >
        delete
      </button>
      <dialog
        ref={dialog}
        onClose={() => {
          setPassword("");
          setError(null);
        }}
      >
        <form onSubmit={submit}>
          <div className="card-head">
            <h2>Delete {what}?</h2>
          </div>
          {detail && <p className="muted">{detail}</p>}
          <div className="row">
            <input
              type="password"
              autoComplete="current-password"
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Admin password"
            />
            <button className="btn btn-danger" type="submit" disabled={busy || !password}>
              Delete
            </button>
            <button className="btn" type="button" onClick={() => dialog.current?.close()}>
              Cancel
            </button>
          </div>
          {error && <p className="error">{error}</p>}
        </form>
      </dialog>
    </>
  );
}
