import { expect, test } from "vitest";
import type { Matchday } from "../api/matches";
import { dayInBerlin, formatDayRange } from "./format";
import { currentMatchday } from "./matchdays";

const md = (no: number, dateFrom: string | null, dateTo: string | null): Matchday => ({ id: no, season: 1, no, dateFrom, dateTo, setNo: null });
const days = [md(2, "2026-09-21", "2026-10-04"), md(1, "2026-09-07", "2026-09-20"), md(3, null, null)];

test("picks the running matchday, else the next, else the last", () => {
  expect(currentMatchday(days, "2026-09-20")?.no).toBe(1);
  expect(currentMatchday(days, "2026-09-21")?.no).toBe(2);
  expect(currentMatchday(days, "2026-01-01")?.no).toBe(1);
  expect(currentMatchday(days, "2027-01-01")?.no).toBe(2);
  expect(currentMatchday([md(1, null, null)], "2026-01-01")).toBeUndefined();
});

test("formats days without shifting them", () => {
  expect(formatDayRange("2026-11-02", "2026-11-15")).toBe("02.11.–15.11.2026");
  expect(formatDayRange("2026-11-02", null)).toBe("02.11.2026");
  expect(formatDayRange(null, null)).toBeNull();
  expect(dayInBerlin(new Date("2026-11-04T23:30:00Z"))).toBe("2026-11-05");
});
