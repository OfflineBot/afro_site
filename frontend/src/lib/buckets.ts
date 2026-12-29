import type { Group, Model } from "./api";
import { groupColor, shade } from "./colors";

export const UNGROUPED = 0;

export type Bucket = {
  id: number;
  group: Group | null;
  name: string;
  models: Model[];
};

export function buckets(groups: Group[], models: Model[]): Bucket[] {
  const out: Bucket[] = groups.map((group) => ({
    id: group.id,
    group,
    name: group.name,
    models: models.filter((m) => m.group_id === group.id),
  }));
  const loose = models.filter((m) => m.group_id === null);
  if (loose.length > 0) out.push({ id: UNGROUPED, group: null, name: "ungrouped", models: loose });
  return out;
}

export function modelColors(all: Bucket[]) {
  const colors = new Map<number, string>();
  all.forEach((bucket, index) => {
    const base = groupColor(bucket.group ? index : -1);
    bucket.models.forEach((model, i) => colors.set(model.id, shade(base, i, bucket.models.length)));
  });
  return (id: number) => colors.get(id) ?? "#6e6d78";
}
