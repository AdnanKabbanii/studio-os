export const periods = ["this_month", "last_month", "last_30_days"] as const;
export type Period = (typeof periods)[number];
export type DateRange = { from: string; to: string };

export const isPeriod = (v: unknown): v is Period =>
  typeof v === "string" && (periods as readonly string[]).includes(v);

const dayMs = 24 * 60 * 60 * 1000;

// en-CA formats a calendar date as YYYY-MM-DD in the given time zone.
export function zonedDate(now: Date, timeZone: string): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(now);
}

function parts(now: Date, timeZone: string) {
  const [year, month, day] = zonedDate(now, timeZone).split("-").map(Number);
  return { year: year ?? 1970, month: month ?? 1, day: day ?? 1 };
}

const iso = (year: number, month: number, day: number) =>
  new Date(Date.UTC(year, month - 1, day)).toISOString().slice(0, 10);

export function rangeFor(period: Period, timeZone = "UTC", now = new Date()): DateRange {
  const { year, month, day } = parts(now, timeZone);
  switch (period) {
    case "this_month":
      return { from: iso(year, month, 1), to: iso(year, month + 1, 0) };
    case "last_month":
      return { from: iso(year, month - 1, 1), to: iso(year, month, 0) };
    case "last_30_days":
      return { from: iso(year, month, day - 29), to: iso(year, month, day) };
  }
}

export function todayIn(timeZone = "UTC", now = new Date()): string {
  return zonedDate(now, timeZone);
}

export function datesIn(range: DateRange): string[] {
  const start = Date.parse(`${range.from}T00:00:00Z`);
  const end = Date.parse(`${range.to}T00:00:00Z`);
  const out: string[] = [];
  for (let t = start; t <= end; t += dayMs) out.push(new Date(t).toISOString().slice(0, 10));
  return out;
}
