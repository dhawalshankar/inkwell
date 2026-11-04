import { afterEach, expect, test, vi } from "vitest";
import { ApiError, getJSON, isClientError } from "./client";

afterEach(() => vi.unstubAllGlobals());

test("parses the server's typed error", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: { code: "not_found", message: "Weg" } }, { status: 404 })));
  const err = await getJSON("/api/x").catch((e: unknown) => e);
  expect(err).toBeInstanceOf(ApiError);
  expect(err).toMatchObject({ status: 404, code: "not_found", message: "Weg" });
  expect(isClientError(err)).toBe(true);
});

test("copes with a non-JSON error body", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => new Response("Bad Gateway", { status: 502 })));
  await expect(getJSON("/api/x")).rejects.toMatchObject({ status: 502, code: "http_502" });
});

test("a 2xx body that isn't JSON becomes a German error, not a SyntaxError", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => new Response("<!doctype html>", { status: 200 })));
  await expect(getJSON("/api/x")).rejects.toMatchObject({ code: "bad_response", message: "Der Server hat unerwartet geantwortet." });
});

test("reports a network failure as such", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("Failed to fetch"); }));
  const err = await getJSON("/api/x").catch((e: unknown) => e);
  expect(err).toMatchObject({ status: 0, code: "network" });
  expect(isClientError(err)).toBe(false);
});
