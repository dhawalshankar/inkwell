import { useCallback, useState } from "react";

export type ThemePreference = "system" | "light" | "dark";

// Dark is the site's look, so it is what a visitor gets until they choose
// otherwise; "system" follows the device's setting.
export const defaultTheme: ThemePreference = "dark";

const storageKey = "inkwell.theme";

export function readThemePreference(): ThemePreference {
  try {
    const v = localStorage.getItem(storageKey);
    if (v === "light" || v === "dark" || v === "system") return v;
  } catch {
    // Storage can be blocked (private mode, site data disabled); fall back to the default.
  }
  return defaultTheme;
}

export function applyThemePreference(pref: ThemePreference) {
  document.documentElement.dataset.theme = pref;
}

export function useThemePreference() {
  const [pref, setPref] = useState(readThemePreference);
  const update = useCallback((next: ThemePreference) => {
    setPref(next);
    applyThemePreference(next);
    try {
      localStorage.setItem(storageKey, next);
    } catch {
      // Not persisted; the choice still holds for this page view.
    }
  }, []);
  return [pref, update] as const;
}
