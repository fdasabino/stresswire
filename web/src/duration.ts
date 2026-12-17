export function durationMs(value: string) {
  if (value === "0") return 0;
  let text = value.replace(/^\+/, "");
  let ms = 0;
  const scale: Record<string, number> = {
    ns: 1e-6,
    us: 0.001,
    µs: 0.001,
    μs: 0.001,
    ms: 1,
    s: 1000,
    m: 60000,
    h: 3600000,
  };
  if (!text) return NaN;
  while (text) {
    const part = /^(\d+\.?\d*|\.\d+)(ns|us|µs|μs|ms|s|m|h)/.exec(text);
    if (!part) return NaN;
    ms += Number(part[1]) * scale[part[2]];
    text = text.slice(part[0].length);
  }
  return ms;
}

export function summaryDuration(value?: string) {
  if (value === undefined) return "—";
  const milliseconds = durationMs(value);
  if (!Number.isFinite(milliseconds)) return value;
  if (milliseconds === 0) return "0 s";

  if (milliseconds >= 59950) {
    const tenths = Math.round(milliseconds / 100);
    const hours = Math.floor(tenths / 36000);
    const minutes = Math.floor(tenths / 600) % 60;
    const seconds = (tenths % 600) / 10;
    return [
      hours && hours + " h",
      minutes && minutes + " min",
      seconds && seconds + " s",
    ]
      .filter(Boolean)
      .join(" ");
  }

  const units = [
    [1e-6, "ns"],
    [0.001, "µs"],
    [1, "ms"],
    [1000, "s"],
  ] as const;
  for (const [scale, unit] of units) {
    const rounded = Number((milliseconds / scale).toPrecision(3));
    if ((rounded >= 1 && rounded < 1000) || unit === "s")
      return rounded + " " + unit;
  }
  return value;
}
