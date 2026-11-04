import { act, renderHook } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { applyThemePreference, readThemePreference, useThemePreference } from "./theme";

afterEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.theme;
});

test("defaults to the system scheme", () => {
  expect(readThemePreference()).toBe("system");
  localStorage.setItem("inkwell.theme", "garbage");
  expect(readThemePreference()).toBe("system");
});

test("pins and unpins the scheme on <html>", () => {
  applyThemePreference("dark");
  expect(document.documentElement.dataset.theme).toBe("dark");
  applyThemePreference("system");
  expect(document.documentElement.dataset.theme).toBeUndefined();
});

test("persists the choice", () => {
  const { result } = renderHook(() => useThemePreference());
  act(() => result.current[1]("light"));
  expect(result.current[0]).toBe("light");
  expect(readThemePreference()).toBe("light");
  expect(document.documentElement.dataset.theme).toBe("light");
  act(() => result.current[1]("system"));
  expect(localStorage.getItem("inkwell.theme")).toBeNull();
});
