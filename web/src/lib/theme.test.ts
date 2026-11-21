import { act, renderHook } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { applyThemePreference, readThemePreference, useThemePreference } from "./theme";

afterEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

test("defaults to dark", () => {
  expect(readThemePreference()).toBe("dark");
  localStorage.setItem("inkwell.theme", "garbage");
  expect(readThemePreference()).toBe("dark");
  localStorage.setItem("inkwell.theme", "system");
  expect(readThemePreference()).toBe("system");
});

test("sets the scheme on <html>", () => {
  applyThemePreference("light");
  expect(document.documentElement.dataset.theme).toBe("light");
  applyThemePreference("system");
  expect(document.documentElement.dataset.theme).toBe("system");
});

test("persists the choice", () => {
  const { result } = renderHook(() => useThemePreference());
  act(() => result.current[1]("light"));
  expect(result.current[0]).toBe("light");
  expect(readThemePreference()).toBe("light");
  expect(document.documentElement.dataset.theme).toBe("light");
  act(() => result.current[1]("system"));
  expect(localStorage.getItem("inkwell.theme")).toBe("system");
});
