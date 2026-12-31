import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getConnection, reportServerReachable } from "../state/connection";
import { apiClient, apiFetch, UnreachableError } from "./client";

beforeEach(() => reportServerReachable(true));
afterEach(() => vi.restoreAllMocks());

function respond(response: Response) {
  vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
}

describe("reaching the server", () => {
  it("explains a failed read in plain words and notes the server is unreachable", async () => {
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(apiClient.GET("/health")).rejects.toThrow(/no saved copy on this device/);
    expect(getConnection()).toBe("unreachable");
  });

  it("says a failed change did not go through", async () => {
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(apiFetch("/api/v1/photos", { method: "POST" })).rejects.toThrow(/didn't go through/);
  });

  it("treats a proxy's gateway page as unreachable", async () => {
    respond(new Response("<html>", { status: 502, headers: { "Content-Type": "text/html" } }));
    await expect(apiClient.GET("/health")).rejects.toBeInstanceOf(UnreachableError);
    expect(getConnection()).toBe("unreachable");
  });

  it("does not mistake the server's own 503 for being unreachable", async () => {
    respond(
      new Response(JSON.stringify({ title: "Down", status: 503 }), {
        status: 503,
        headers: { "Content-Type": "application/problem+json" },
      }),
    );
    const { response } = await apiClient.GET("/health");
    expect(response.status).toBe(503);
    expect(getConnection()).toBe("online");
  });

  it("knows a saved copy is not proof of a connection, and a live answer is", async () => {
    const headers = { "Content-Type": "application/json" };
    respond(new Response("{}", { headers: { ...headers, "X-Offline-Copy": "2026-01-01T00:00:00Z" } }));
    await apiClient.GET("/health");
    expect(getConnection()).toBe("unreachable");

    respond(new Response("{}", { headers }));
    await apiClient.GET("/health");
    expect(getConnection()).toBe("online");
  });

  it("passes a cancelled request through untouched", async () => {
    vi.spyOn(globalThis, "fetch").mockRejectedValue(new DOMException("stop", "AbortError"));
    await expect(apiFetch("/x")).rejects.toMatchObject({ name: "AbortError" });
    expect(getConnection()).toBe("online");
  });
});
