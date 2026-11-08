import { useCallback, useSyncExternalStore } from "react";

const storageKey = "inkwell.myTeam";
const listeners = new Set<() => void>();

function read(): string | null {
  try {
    return localStorage.getItem(storageKey);
  } catch {
    // Storage can be blocked (private mode, site data disabled); nobody is followed then.
    return null;
  }
}

function subscribe(onChange: () => void) {
  listeners.add(onChange);
  window.addEventListener("storage", onChange);
  return () => {
    listeners.delete(onChange);
    window.removeEventListener("storage", onChange);
  };
}

// useMyTeam is the team a visitor marked as theirs: kept in this browser only,
// no account needed. Every caller re-renders when it changes.
export function useMyTeam() {
  const slug = useSyncExternalStore(subscribe, read, () => null);
  const setMyTeam = useCallback((next: string | null) => {
    try {
      if (next) localStorage.setItem(storageKey, next);
      else localStorage.removeItem(storageKey);
    } catch {
      // Not persisted; nothing else to do.
    }
    listeners.forEach((l) => l());
  }, []);
  return [slug, setMyTeam] as const;
}
