import { lazy, type ComponentType } from "react";

let pending = 0;
const listeners = new Set<() => void>();

// React calls the loader while rendering, where no other component may be
// updated, so listeners hear about it a moment later.
const notify = () => queueMicrotask(() => listeners.forEach((l) => l()));

// lazyRoute is lazy() that counts its chunk as loading until it arrives, for
// the route progress bar.
export function lazyRoute<T extends ComponentType<object>>(load: () => Promise<{ default: T }>) {
  return lazy(() => {
    pending++;
    notify();
    return load().finally(() => {
      pending--;
      notify();
    });
  });
}

export function subscribeLoading(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export const routesLoading = () => pending > 0;
