# Afro Sites API

Version 1.1. This contract is stable: paths, fields and status codes listed here do not change.
New optional fields may be added to responses later; clients must ignore fields they do not know.

Base URL: `https://afro.offlinebot.app/api` (locally `http://localhost:8764/api`).
All bodies are JSON (`Content-Type: application/json`). Errors always look like
`{"error": "message"}`.

## For agents: submit results

Agents only need one endpoint. It needs no authentication. A submission does **not** change the
board: it waits in the *Approve* tab until an admin approves or rejects it.

Submissions only ever add **new** models. A model that is already on the board is never
changed through this endpoint; a name that exists is refused with `409`.

### `POST /submissions`

```json
{
  "group": "Qwen3.5 4B",
  "model": "qwen3.5-4b-sft-v2",
  "note": "lr 1e-5, 3 epochs",
  "scores": { "Math": 61.2, "Code": 40 }
}
```

| Field | Type | Required | Rules |
|---|---|---|---|
| `group` | string | yes | 1–120 chars, trimmed. Group the model belongs to. Created on approve if it does not exist. |
| `model` | string | yes | 1–120 chars, trimmed. Must not exist on the board yet (see `GET /models`); names are unique across the board. |
| `note` | string | no | up to 1000 chars. |
| `scores` | object | no | task name → number 0–100, at most 200 entries. Task names must match existing tasks exactly (see `GET /tasks`). |

On approve the model is created in `group` with the scores sent. The admin may correct the
model name, group and note before approving, so the model can end up under a different name.

Responses:

| Status | Meaning |
|---|---|
| `201` | Accepted for review. Body: the stored submission (below). |
| `400` | Invalid body, missing `group`/`model`, value outside 0–100, or `unknown task "X"`. |
| `409` | `model already exists`: pick another name. |
| `429` | 500 submissions are already pending; try again after the admin worked through them. |

```json
{
  "id": 12,
  "group": "Qwen3.5 4B",
  "model": "qwen3.5-4b-sft-v2",
  "note": "lr 1e-5, 3 epochs",
  "scores": { "Code": 40, "Math": 61.2 },
  "created_at": "2026-12-29T11:42:27Z"
}
```

Example:

```sh
curl -X POST https://afro.offlinebot.app/api/submissions \
  -H 'Content-Type: application/json' \
  -d '{"group":"Qwen3.5 4B","model":"qwen3.5-4b-sft-v2","scores":{"Math":61.2}}'
```

### Reading the board (no authentication)

| Method | Path | Returns |
|---|---|---|
| GET | `/tasks` | `[{"id", "name", "position"}]`, in board order |
| GET | `/groups` | `[{"id", "name", "position"}]`, in board order |
| GET | `/models` | `[{"id", "name", "note", "position", "group_id"}]`, `group_id` is `null` for ungrouped |
| GET | `/scores` | `[{"model_id", "task_id", "value", "computed"}]`, `value` is `null` while only marked computed |
| GET | `/health` | `{"ok": true}` |

## Admin

Everything below needs `Authorization: Bearer <token>`. Get the token with
`POST /login {"password": "..."}` → `{"token": "..."}` (`401` on a wrong password).
`GET /session` → `{"admin": true|false}` tells whether the sent token is valid.

Deleting additionally needs the admin password in the header `X-Admin-Password`;
a missing or wrong one answers `403`.

| Method | Path | Body | Returns |
|---|---|---|---|
| GET | `/submissions` | — | pending submissions, oldest first |
| POST | `/submissions/:id/approve` | optional `{"model", "group", "note"}` | the created model; `409` if the name exists |
| DELETE | `/submissions/:id` | — | `204`, submission rejected |
| POST | `/groups` | `{"name"}` | `201` group |
| PATCH | `/groups/:id` | `{"name"}` | group |
| PUT | `/groups/order` | `{"ids": [..]}` | all groups |
| DELETE | `/groups/:id` | — (+ `X-Admin-Password`) | `204`, its models become ungrouped |
| POST | `/models` | `{"name", "group_id"}` | `201` model |
| PATCH | `/models/:id` | `{"name", "note", "group_id"}` | model; replaces all three fields |
| PUT | `/models/order` | `{"ids": [..]}` | all models |
| DELETE | `/models/:id` | — (+ `X-Admin-Password`) | `204`, model and its scores removed |
| POST | `/tasks` | `{"name"}` | `201` task |
| PATCH | `/tasks/:id` | `{"name"}` | task |
| PUT | `/tasks/order` | `{"ids": [..]}` | all tasks |
| DELETE | `/tasks/:id` | — (+ `X-Admin-Password`) | `204`, task and its scores removed |
| PUT | `/scores` | `{"model_id", "task_id", "value", "computed"}` | score, or `204` when removed |

`POST /submissions/:id/approve` uses the submitted values for every field left out; with no
body it approves the submission as sent. It never overwrites a model: a name that exists by then
answers `409 model already exists` and the submission stays pending.

`PUT /*/order` takes the ids in their new order; the ids may be a subset (e.g. the models of
one group), which are then ordered among themselves.

`PUT /scores`: a `value` (0–100) implies `computed`. `{"value": null, "computed": true}` marks a
task as computed without a number. Neither removes the score.

Common errors: `404` unknown id, `409` name already exists, `400` invalid input.
