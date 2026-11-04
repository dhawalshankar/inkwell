import { useCallback, useState } from "react";

export type ThemePreference = "system" | "light" | "dark";

const storageKey = "inkwell.theme";

export function readThemePreference(): ThemePreference {
  try {
    const v = localStorage.getItem(storageKey);
    if (v === "light" || v === "dark") return v;
  } catch {
    // Storage can be blocked (private mode, site data disabled); fall back to the system.
  }
  return "system";
}

export function applyThemePreference(pref: ThemePreference) {
  const root = document.documentElement;
  if (pref === "system") delete root.dataset.theme;
  else root.dataset.theme = pref;
}

export function useThemePreference() {
  const [pref, setPref] = useState(readThemePreference);
  const update = useCallback((next: ThemePreference) => {
    setPref(next);
    applyThemePreference(next);
    try {
      if (next === "system") localStorage.removeItem(storageKey);
      else localStorage.setItem(storageKey, next);
    } catch {
      // Not persisted; the choice still holds for this page view.
    }
  }, []);
  return [pref, update] as const;
}
