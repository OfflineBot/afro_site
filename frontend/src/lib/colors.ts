export const SERIES = [
  "#ea83a5",
  "#90b99f",
  "#aca1cf",
  "#e6b99d",
  "#f5a191",
  "#e29eca",
  "#c1c0d4",
];

export const groupColor = (index: number) =>
  index < 0 ? "#6e6d78" : SERIES[index % SERIES.length];

function mix(hex: string, target: number, amount: number) {
  const n = parseInt(hex.slice(1), 16);
  const channel = (shift: number) => {
    const c = (n >> shift) & 255;
    return Math.round(c + (target - c) * amount);
  };
  return `rgb(${channel(16)} ${channel(8)} ${channel(0)})`;
}

export function shade(base: string, index: number, count: number) {
  if (count <= 1) return base;
  const t = index / (count - 1);
  const amount = -0.4 + t * 0.65;
  return amount < 0 ? mix(base, 0, -amount) : mix(base, 255, amount);
}
