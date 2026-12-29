import { useEffect, useState, type ReactNode } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Rectangle,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { format } from "../lib/format";
import type { Model, Score, Task } from "../lib/api";
import type { Bucket } from "../lib/buckets";

type Props = {
  buckets: Bucket[];
  tasks: Task[];
  cell: (modelId: number, taskId: number) => Score | undefined;
  colorOf: (modelId: number) => string;
  filters: ReactNode;
};

export default function ScoreChart({ buckets, tasks, cell, colorOf, filters }: Props) {
  const models: Model[] = buckets.flatMap((b) => b.models);

  const rows = tasks.map((task) => {
    const row: Record<string, string | number> = { name: task.name };
    for (const model of models) {
      const score = cell(model.id, task.id);
      if (score?.value != null) {
        row["k" + model.id] = score.value;
      } else if (score?.computed) {
        row["k" + model.id] = 0;
        row["p" + model.id] = 1;
      }
    }
    return row;
  });

  const pending = rows.reduce(
    (sum, row) => sum + models.filter((m) => row["p" + m.id]).length,
    0,
  );
  const width = useWidth();
  const tilted = tasks.length * 90 > width;

  return (
    <div className="card chart-card">
      <div className="card-head chart-head">
        <h2>Compare</h2>
        {filters}
      </div>

      {models.length === 0 || tasks.length === 0 ? (
        <div className="empty">nothing selected</div>
      ) : (
        <>
          <div className="chart-wrap">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={rows} margin={{ top: 8, right: 8, left: 0, bottom: 0 }} barGap={1}>
                <CartesianGrid vertical={false} stroke="var(--surface0)" />
                <XAxis
                  dataKey="name"
                  interval={0}
                  tickLine={false}
                  axisLine={{ stroke: "var(--surface0)" }}
                  tick={{ fill: "var(--subtext0)", fontSize: tilted ? 11 : 12 }}
                  angle={tilted ? -35 : 0}
                  textAnchor={tilted ? "end" : "middle"}
                  height={tilted ? 64 : 30}
                />
                <YAxis
                  domain={[0, 100]}
                  ticks={[0, 25, 50, 75, 100]}
                  width={36}
                  tickLine={false}
                  axisLine={false}
                  tick={{ fill: "var(--subtext0)", fontSize: 12 }}
                />
                <Tooltip
                  content={<ChartTooltip />}
                  cursor={{ fill: "var(--surface0)", fillOpacity: 0.4 }}
                />
                {models.map((model) => (
                  <Bar
                    key={model.id}
                    dataKey={"k" + model.id}
                    name={model.name}
                    fill={colorOf(model.id)}
                    maxBarSize={24}
                    shape={<BarShape />}
                    isAnimationActive={false}
                  />
                ))}
              </BarChart>
            </ResponsiveContainer>
          </div>
          <div className="legend">
            {buckets.map((bucket) => (
              <div className="legend-group" key={bucket.id}>
                <span className="legend-title">{bucket.name}</span>
                {bucket.models.map((model) => (
                  <span key={model.id}>
                    <span className="swatch" style={{ backgroundColor: colorOf(model.id) }} />
                    {model.name}
                  </span>
                ))}
              </div>
            ))}
          </div>
          {pending > 0 && (
            <p className="muted chart-foot">
              <span className="swatch-outline" /> {pending} computed, score still missing
            </p>
          )}
        </>
      )}
    </div>
  );
}

function useWidth() {
  const [width, setWidth] = useState(innerWidth);
  useEffect(() => {
    const update = () => setWidth(innerWidth);
    addEventListener("resize", update);
    return () => removeEventListener("resize", update);
  }, []);
  return width;
}

type BarShapeProps = {
  x?: number;
  y?: number;
  width?: number;
  height?: number;
  fill?: string;
  dataKey?: string;
  payload?: Record<string, string | number>;
};

function BarShape(props: BarShapeProps) {
  const { x = 0, y = 0, width = 0, fill, dataKey, payload } = props;
  if (!payload?.["p" + String(dataKey).slice(1)]) {
    return <Rectangle {...props} radius={[3, 3, 0, 0]} />;
  }
  const height = 12;
  return (
    <rect
      x={x}
      y={y - height}
      width={width}
      height={height}
      rx={3}
      fill="none"
      stroke={fill}
      strokeWidth={1.5}
      strokeDasharray="3 2"
    />
  );
}

type TooltipPayload = {
  name?: string;
  value?: number;
  color?: string;
  dataKey?: string;
  payload?: Record<string, string | number>;
};

function ChartTooltip({
  active,
  label,
  payload,
}: {
  active?: boolean;
  label?: string;
  payload?: TooltipPayload[];
}) {
  if (!active || !payload?.length) return null;
  const isPending = (item: TooltipPayload) =>
    Boolean(item.payload?.["p" + String(item.dataKey).slice(1)]);
  const items = [...payload].sort((a, b) => {
    if (isPending(a) !== isPending(b)) return isPending(a) ? 1 : -1;
    return (b.value ?? 0) - (a.value ?? 0);
  });

  return (
    <div className="tooltip">
      <div className="tooltip-title">{label}</div>
      {items.map((item) => (
        <div className="tooltip-row" key={item.name}>
          <span
            className={isPending(item) ? "swatch-outline" : "swatch"}
            style={isPending(item) ? { borderColor: item.color } : { backgroundColor: item.color }}
          />
          {item.name}
          <span className="val">{isPending(item) ? "pending" : format(item.value ?? 0)}</span>
        </div>
      ))}
    </div>
  );
}
