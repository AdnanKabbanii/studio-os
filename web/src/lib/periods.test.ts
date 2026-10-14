import { describe, expect, it } from "vitest";
import { datesIn, isPeriod, rangeFor, todayIn } from "./periods";

describe("periods", () => {
  const lateEvening = new Date("2026-10-31T22:30:00Z");
  const ahead = "Etc/GMT-3";

  it("uses the given time zone, not the UTC date", () => {
    expect(todayIn("UTC", lateEvening)).toBe("2026-10-31");
    expect(todayIn(ahead, lateEvening)).toBe("2026-11-01");
  });

  it("computes each period in that time zone", () => {
    expect(rangeFor("this_month", ahead, lateEvening)).toEqual({
      from: "2026-11-01",
      to: "2026-11-30",
    });
    expect(rangeFor("last_month", ahead, lateEvening)).toEqual({
      from: "2026-10-01",
      to: "2026-10-31",
    });
    expect(rangeFor("last_30_days", ahead, lateEvening)).toEqual({
      from: "2026-10-03",
      to: "2026-11-01",
    });
  });

  it("crosses the year boundary", () => {
    const newYear = new Date("2027-01-15T09:00:00Z");
    expect(rangeFor("last_month", "UTC", newYear)).toEqual({
      from: "2026-12-01",
      to: "2026-12-31",
    });
  });

  it("lists every day in a range", () => {
    const days = datesIn({ from: "2026-02-27", to: "2026-03-02" });
    expect(days).toEqual(["2026-02-27", "2026-02-28", "2026-03-01", "2026-03-02"]);
  });

  it("only accepts known periods", () => {
    expect(isPeriod("last_month")).toBe(true);
    expect(isPeriod("toString")).toBe(false);
    expect(isPeriod(undefined)).toBe(false);
  });
});
