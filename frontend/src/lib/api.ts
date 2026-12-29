export type Group = { id: number; name: string; position: number };
export type Model = {
  id: number;
  name: string;
  note: string;
  position: number;
  group_id: number | null;
};
export type Task = { id: number; name: string; position: number };
export type Score = {
  model_id: number;
  task_id: number;
  value: number | null;
  computed: boolean;
};
export type Submission = {
  id: number;
  group: string;
  model: string;
  note: string;
  scores: Record<string, number>;
  created_at: string;
};

const TOKEN_KEY = "afro.token";

export const token = {
  get: () => localStorage.getItem(TOKEN_KEY),
  set: (value: string) => localStorage.setItem(TOKEN_KEY, value),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  headers: Record<string, string> = {},
): Promise<T> {
  const auth = token.get();
  const res = await fetch("/api" + path, {
    method,
    cache: "no-store",
    headers: {
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
      ...(auth ? { Authorization: "Bearer " + auth } : {}),
      ...headers,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Error((data as { error?: string })?.error ?? res.statusText);
  return data as T;
}

const remove = (path: string, password: string) =>
  request<void>("DELETE", path, undefined, { "X-Admin-Password": password });

export const api = {
  session: () => request<{ admin: boolean }>("GET", "/session"),
  login: (password: string) => request<{ token: string }>("POST", "/login", { password }),

  groups: () => request<Group[]>("GET", "/groups"),
  createGroup: (name: string) => request<Group>("POST", "/groups", { name }),
  renameGroup: (id: number, name: string) => request<Group>("PATCH", `/groups/${id}`, { name }),
  reorderGroups: (ids: number[]) => request<Group[]>("PUT", "/groups/order", { ids }),
  deleteGroup: (id: number, password: string) => remove(`/groups/${id}`, password),

  models: () => request<Model[]>("GET", "/models"),
  createModel: (name: string, groupId: number | null) =>
    request<Model>("POST", "/models", { name, group_id: groupId }),
  updateModel: (model: Model) =>
    request<Model>("PATCH", `/models/${model.id}`, {
      name: model.name,
      note: model.note,
      group_id: model.group_id,
    }),
  reorderModels: (ids: number[]) => request<Model[]>("PUT", "/models/order", { ids }),
  deleteModel: (id: number, password: string) => remove(`/models/${id}`, password),

  tasks: () => request<Task[]>("GET", "/tasks"),
  createTask: (name: string) => request<Task>("POST", "/tasks", { name }),
  renameTask: (id: number, name: string) => request<Task>("PATCH", `/tasks/${id}`, { name }),
  reorderTasks: (ids: number[]) => request<Task[]>("PUT", "/tasks/order", { ids }),
  deleteTask: (id: number, password: string) => remove(`/tasks/${id}`, password),

  scores: () => request<Score[]>("GET", "/scores"),
  setScore: (score: Score) => request<Score | void>("PUT", "/scores", score),

  submissions: () => request<Submission[]>("GET", "/submissions"),
  approve: (id: number, edit?: { model: string; group: string; note: string }) =>
    request<Model>("POST", `/submissions/${id}/approve`, edit),
  reject: (id: number) => request<void>("DELETE", `/submissions/${id}`),
};
