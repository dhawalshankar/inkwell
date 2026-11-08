import { vi } from "vitest";

type Listener = (e: Event) => void;

export class FakeEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;
  static instances: FakeEventSource[] = [];
  readonly url: string;
  readyState = 1;
  private listeners = new Map<string, Set<Listener>>();

  constructor(url: string | URL) {
    this.url = String(url);
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, fn: Listener) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(fn);
  }

  removeEventListener(type: string, fn: Listener) {
    this.listeners.get(type)?.delete(fn);
  }

  close() {
    this.readyState = 2;
  }

  emit(type: string, data: unknown) {
    if (this.readyState === 2) return;
    const event = new MessageEvent(type, { data: typeof data === "string" ? data : JSON.stringify(data) });
    this.listeners.get(type)?.forEach((fn) => fn(event));
  }

  // fail is an answer other than 200: the browser closes the stream for good.
  fail() {
    this.readyState = 2;
    this.listeners.get("error")?.forEach((fn) => fn(new Event("error")));
  }

  open() {
    this.readyState = 1;
    this.listeners.get("open")?.forEach((fn) => fn(new Event("open")));
  }

  static get last() {
    return FakeEventSource.instances[FakeEventSource.instances.length - 1];
  }
}

// jsdom has no EventSource.
export function installEventSource() {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  return FakeEventSource;
}
