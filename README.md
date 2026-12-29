# Afro Sites

Score board for models rated on a list of tasks (0–100), grouped by base model. React + Go Fiber + SQLite, all in Docker.
The whole database is one file, `afro.db` in the backend's `/data`.

## Develop

```sh
docker compose up -d
```

Open http://localhost:8764 — the frontend hot-reloads, the backend needs
`docker compose restart backend`. Reset the database with `docker compose down -v`.

## Deploy

```sh
cp .env.example .env     # fill in ADMIN_PASSWORD and TUNNEL_TOKEN
docker compose -f docker-compose.prod.yml up -d --build
```

Builds the frontend into nginx and the backend into a static binary, and brings up a
Cloudflare Tunnel. Reachable locally on `WEB_PORT` (8764 by default) and publicly through
the tunnel.

### Cloudflare Tunnel

1. Zero Trust → Networks → Tunnels → create a tunnel, pick **Docker**, copy the token.
2. Put it in `.env` as `TUNNEL_TOKEN`.
3. In the tunnel's **Public hostname** tab: `afro.offlinebot.xyz` → service URL `http://web:80`. The scheme is required; `web:80` alone is rejected.

`cloudflared` reaches `web` over the compose network, so nothing has to be port-forwarded.

## Use

- **Chart** — bars per task, one bar per model. Pick the *Groups* to compare and the *Tasks*
  to show; *only* next to an entry shows that one alone. Every group has its own colour, its
  models are shades of it.
- **Scores** — one section per group (e.g. `Qwen3.5 4B`), one table per model inside. Models
  without a group are listed under *ungrouped*. Logged in: add groups and models, rename,
  reorder with ↑ ↓, move a model to another group, type scores. Tick *Done* for a task that
  is computed while the number is still pending.
- **Tasks** — the task list. Add, rename, reorder, delete.
- **Approve** — only when logged in. Models sent to the API wait here. Name, group and note can
  be corrected before approving. The API only ever adds new models: a name that is already on
  the board is refused, so nothing is overwritten.
  Submissions with the same name all wait side by side, marked `2× in queue`, and *Approve all*
  leaves them alone: approve the right one, then rename or reject the rest.

Deleting a model, group or task asks for the admin password again. Deleting a group keeps its
models; they become ungrouped. Deleting a model or task removes its scores for good.

Editing needs a password (no user name), kept in `localStorage`. It defaults to `admin`
in the dev stack and comes from `ADMIN_PASSWORD` in the production one.

## Layout

```
backend/    Go Fiber API, schema created and migrated on startup
frontend/   React + Vite; dev server in development, nginx build in production
```

## API

See [API.md](API.md). Scripts submit results with `POST /api/submissions`, which needs no
authentication and lands in *Approve*.

On its first start the backend migrates a database from the task-set version: the default
set's tasks, models and scores are kept (archived ones come back), every other set is dropped.
Take a backup first.

### Backup

Copy `afro.db` while the backend is stopped, or take a consistent copy while it runs with
`sqlite3 afro.db ".backup afro-backup.db"`.
