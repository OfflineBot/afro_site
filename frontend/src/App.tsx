import { useEffect, useState } from "react";
import ApprovePanel from "./components/ApprovePanel";
import FilterMenu from "./components/FilterMenu";
import Login from "./components/Login";
import ScoreChart from "./components/ScoreChart";
import ScoreTables from "./components/ScoreTables";
import TaskPanel from "./components/TaskPanel";
import { api } from "./lib/api";
import { buckets as toBuckets, modelColors } from "./lib/buckets";
import { useData } from "./lib/useData";
import { useSelection } from "./lib/useSelection";

type Tab = "chart" | "scores" | "tasks" | "approve";

const TABS: { id: Tab; label: string; adminOnly?: boolean }[] = [
  { id: "chart", label: "Chart" },
  { id: "scores", label: "Scores" },
  { id: "tasks", label: "Tasks" },
  { id: "approve", label: "Approve", adminOnly: true },
];

const tabFromHash = (): Tab => {
  const hash = location.hash.slice(1) as Tab;
  return TABS.some((t) => t.id === hash) ? hash : "chart";
};

export default function App() {
  const [tab, setTab] = useState<Tab>(tabFromHash);
  const [admin, setAdmin] = useState(false);
  const data = useData(admin);
  const groupFilter = useSelection();
  const modelFilter = useSelection();
  const taskFilter = useSelection();

  useEffect(() => {
    const sync = () => setTab(tabFromHash());
    addEventListener("hashchange", sync);
    return () => removeEventListener("hashchange", sync);
  }, []);

  useEffect(() => {
    api
      .session()
      .then((s) => setAdmin(s.admin))
      .catch(() => setAdmin(false));
  }, []);

  const all = toBuckets(data.groups, data.models);
  const colorOf = modelColors(all);
  const filled = all.filter((b) => b.models.length > 0);
  const groupedModels = filled.flatMap((b) => b.models);
  const groupName = (modelId: number) => filled.find((b) => b.models.some((m) => m.id === modelId))?.name ?? "";
  const shownBuckets = filled
    .filter((b) => groupFilter.isShown(b.id))
    .map((b) => ({ ...b, models: b.models.filter((m) => modelFilter.isShown(m.id)) }))
    .filter((b) => b.models.length > 0);
  const shownTasks = data.tasks.filter((t) => taskFilter.isShown(t.id));
  const activeTab: Tab = tab === "approve" && !admin ? "chart" : tab;
  const pending = data.submissions.length;

  return (
    <div className={activeTab === "chart" ? "app app-fit" : "app"}>
      <header className="topbar">
        <h1>Afro Sites</h1>
        <nav className="tabs" role="tablist">
          {TABS.filter((t) => admin || !t.adminOnly).map(({ id, label }) => (
            <button
              key={id}
              role="tab"
              aria-selected={activeTab === id}
              onClick={() => {
                location.hash = id;
                setTab(id);
              }}
            >
              {label}
              {id === "approve" && pending > 0 && <span className="tab-count">{pending}</span>}
            </button>
          ))}
        </nav>
        <span className="spacer" />
        <Login admin={admin} onChange={setAdmin} />
      </header>

      <main>
        {data.error && <p className="error">{data.error}</p>}

        {data.loading && (
          <div className="card">
            <div className="empty">loading…</div>
          </div>
        )}

        {!data.loading && activeTab === "chart" && (
          <ScoreChart
            buckets={shownBuckets}
            tasks={shownTasks}
            cell={data.cell}
            colorOf={colorOf}
            filters={
              <>
                <FilterMenu
                  label="Groups"
                  items={filled}
                  isShown={groupFilter.isShown}
                  onToggle={groupFilter.toggle}
                  onShowAll={groupFilter.showAll}
                  onHideAll={() => groupFilter.hideAll(filled.map((b) => b.id))}
                  onOnly={(id) => groupFilter.hideAll(filled.filter((b) => b.id !== id).map((b) => b.id))}
                  colorOf={(id) => colorOf(filled.find((b) => b.id === id)?.models[0]?.id ?? -1)}
                  metaOf={(id) => String(filled.find((b) => b.id === id)?.models.length ?? 0)}
                />
                <FilterMenu
                  label="Models"
                  items={groupedModels}
                  isShown={modelFilter.isShown}
                  onToggle={modelFilter.toggle}
                  onShowAll={modelFilter.showAll}
                  onHideAll={() => modelFilter.hideAll(groupedModels.map((m) => m.id))}
                  onOnly={(id) => {
                    modelFilter.hideAll(groupedModels.filter((m) => m.id !== id).map((m) => m.id));
                    groupFilter.showAll();
                  }}
                  colorOf={colorOf}
                  sectionOf={groupName}
                />
                <FilterMenu
                  label="Tasks"
                  items={data.tasks}
                  isShown={taskFilter.isShown}
                  onToggle={taskFilter.toggle}
                  onShowAll={taskFilter.showAll}
                  onHideAll={() => taskFilter.hideAll(data.tasks.map((t) => t.id))}
                  onOnly={(id) => taskFilter.hideAll(data.tasks.filter((t) => t.id !== id).map((t) => t.id))}
                />
              </>
            }
          />
        )}

        {!data.loading && activeTab === "scores" && (
          <ScoreTables data={data} buckets={all} admin={admin} colorOf={colorOf} />
        )}

        {!data.loading && activeTab === "tasks" && <TaskPanel data={data} admin={admin} />}

        {!data.loading && activeTab === "approve" && <ApprovePanel data={data} />}
      </main>
    </div>
  );
}
