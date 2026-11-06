import { de } from "../i18n/de";

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly field?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  return request<T>(path, { signal, headers: { Accept: "application/json" } }, signal);
}

// postJSON sends body as JSON (the API refuses anything else on POST) and
// returns the JSON answer, or null for 204 No Content.
export async function postJSON<T>(path: string, body: unknown): Promise<T> {
  return request<T>(path, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

// postFile sends a file as the request body, typed by its own type.
export async function postFile<T>(path: string, file: Blob): Promise<T> {
  return request<T>(path, {
    method: "POST",
    headers: { Accept: "application/json", "Content-Type": file.type },
    body: file,
  });
}

async function request<T>(path: string, init: RequestInit, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch (err) {
    if (signal?.aborted) throw err;
    throw new ApiError(0, "network", de.errors.network);
  }
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: { code?: string; message?: string; field?: string } } | null;
    throw new ApiError(res.status, body?.error?.code ?? `http_${res.status}`, body?.error?.message ?? `HTTP ${res.status}`, body?.error?.field);
  }
  if (res.status === 204) return null as T;
  try {
    return (await res.json()) as T;
  } catch (err) {
    if (signal?.aborted) throw err;
    throw new ApiError(res.status, "bad_response", de.errors.badResponse);
  }
}

export function isClientError(err: unknown) {
  return err instanceof ApiError && err.status >= 400 && err.status < 500;
}

// fieldError is err's message if it is about the field; formError is its
// message unless it is about one of the form's fields, which show it there.
export function fieldError(err: Error | null | undefined, field: string) {
  return err instanceof ApiError && err.field === field ? err.message : undefined;
}

export function formError(err: Error | null | undefined, fields: readonly string[]) {
  if (!err) return undefined;
  return err instanceof ApiError && err.field && fields.includes(err.field) ? undefined : err.message;
}
