import { useCallback, useEffect, useState } from "react";
import { api, type Group, type Model, type Score, type Submission, type Task } from "./api";

export type Data = {
  groups: Group[];
  models: Model[];
  tasks: Task[];
  submissions: Submission[];
  cell: (modelId: number, taskId: number) => Score | undefined;
  reload: () => Promise<void>;
  loading: boolean;
  error: string | null;
};

export function useData(admin: boolean): Data {
  const [groups, setGroups] = useState<Group[]>([]);
  const [models, setModels] = useState<Model[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [scores, setScores] = useState<Score[]>([]);
  const [submissions, setSubmissions] = useState<Submission[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const reload = useCallback(async () => {
    try {
      const [g, m, t, s, sub] = await Promise.all([
        api.groups(),
        api.models(),
        api.tasks(),
        api.scores(),
        admin ? api.submissions() : Promise.resolve([]),
      ]);
      setGroups(g);
      setModels(m);
      setTasks(t);
      setScores(s);
      setSubmissions(sub);
      setError(null);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const byCell = new Map(scores.map((s) => [`${s.model_id}:${s.task_id}`, s]));

  return {
    groups,
    models,
    tasks,
    submissions,
    cell: (modelId, taskId) => byCell.get(`${modelId}:${taskId}`),
    reload,
    loading,
    error,
  };
}
