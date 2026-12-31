import { describe, expect, it } from "vitest";
import {
  buildRuntimeCaching,
  mapOriginsFrom,
  OFFLINE_CACHE_PREFIX,
  OFFLINE_COPY_HEADER,
} from "./runtimeCaching";

const ORIGIN = "https://coffee.example";
const rules = buildRuntimeCaching({ mapOrigins: ["https://tiles.openfreemap.org"] });

/** Service worker code is built from each function's source text, so tests run that text, not the closure. */
function fromSource<T>(fn: unknown): T {
  return new Function(`return (${String(fn)});`)() as T;
}

function ruleFor(href: string) {
  const url = new URL(href, ORIGIN);
  const sameOrigin = url.origin === ORIGIN;
  return rules.find((rule) => {
    if (rule.urlPattern instanceof RegExp) {
      return rule.urlPattern.test(url.href);
    }
    return fromSource<(o: { url: URL; sameOrigin: boolean }) => boolean>(rule.urlPattern)({
      url,
      sameOrigin,
    });
  });
}

type Plugin = {
  cacheWillUpdate: (o: { response: Response }) => Promise<Response | null>;
  fetchDidSucceed: (o: { response: Response }) => Promise<Response>;
};

function readsPlugin(): Plugin {
  const plugin = ruleFor("/api/v1/shops/s1")?.options?.plugins?.[0] as unknown as Plugin;
  return {
    cacheWillUpdate: fromSource(plugin.cacheWillUpdate),
    fetchDidSucceed: fromSource(plugin.fetchDidSucceed),
  };
}

function json(body: unknown, status = 200, type = "application/json") {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": type } });
}

describe("runtime caching rules", () => {
  it.each([
    "/api/v1/auth/me",
    "/api/v1/auth/status",
    "/api/v1/auth/invites",
    "/api/v1/notes/shop/s1",
  ])("never caches %s", (path) => {
    const rule = ruleFor(path);
    expect(rule?.handler).toBe("NetworkOnly");
    expect(rule?.options?.cacheName).toBeUndefined();
  });

  it.each([
    "/api/v1/search?q=v60",
    "/api/v1/places/search?q=cafe",
    "/api/v1/shops?q=secret+spot",
    "/account",
    "https://elsewhere.example/api/v1/shops",
  ])("leaves %s to the network", (path) => {
    expect(ruleFor(path)).toBeUndefined();
  });

  it.each([
    ["/api/v1/shops", "NetworkFirst"],
    ["/api/v1/beans/b1", "NetworkFirst"],
    ["/api/v1/visits?limit=20", "NetworkFirst"],
    ["/api/v1/health", "NetworkFirst"],
    ["/api/v1/photos?target_id=s1", "NetworkFirst"],
    ["/api/v1/photos/p1/thumb", "StaleWhileRevalidate"],
    ["/api/v1/photos/p1/file", "StaleWhileRevalidate"],
    ["https://tiles.openfreemap.org/planet/1/2/3.pbf", "StaleWhileRevalidate"],
  ])("keeps %s with %s in a cache that sign-out clears", (path, handler) => {
    const rule = ruleFor(path);
    expect(rule?.handler).toBe(handler);
    expect(rule?.options?.cacheName?.startsWith(OFFLINE_CACHE_PREFIX)).toBe(true);
  });

  it("takes map hosts from the configured style URLs", () => {
    expect(
      mapOriginsFrom(["https://maps.example/a.json", undefined, "https://maps.example/b.json", "/x"]),
    ).toEqual(["https://maps.example"]);
  });
});

describe("saved copies of API reads", () => {
  it("drops private notes at any depth and says they were withheld", async () => {
    const saved = await readsPlugin().cacheWillUpdate({
      response: json({ shop: { id: "s1" }, my_note: { body: "SECRET" }, nested: [{ my_note: { body: "SECRET" } }] }),
    });
    const text = await saved!.text();
    expect(text).not.toContain("SECRET");
    expect(JSON.parse(text)).toEqual({
      shop: { id: "s1" },
      my_note: null,
      my_note_withheld: true,
      nested: [{ my_note: null, my_note_withheld: true }],
    });
  });

  it("marks the copy so the app can tell it from a live answer", async () => {
    const saved = await readsPlugin().cacheWillUpdate({ response: json({ items: [] }) });
    expect(Date.parse(saved!.headers.get(OFFLINE_COPY_HEADER) ?? "")).not.toBeNaN();
  });

  it.each([401, 403, 404, 500])("does not save a %d answer", async (status) => {
    expect(await readsPlugin().cacheWillUpdate({ response: json({}, status) })).toBeNull();
  });

  it("does not save anything that isn't JSON", async () => {
    const response = new Response("<html>", { headers: { "Content-Type": "text/html" } });
    expect(await readsPlugin().cacheWillUpdate({ response })).toBeNull();
  });

  it("treats a proxy's 502 as unreachable but passes the server's own errors through", async () => {
    const { fetchDidSucceed } = readsPlugin();
    await expect(fetchDidSucceed({ response: new Response("Bad Gateway", { status: 502 }) })).rejects.toThrow();
    const own = json({ title: "x" }, 503, "application/problem+json");
    await expect(fetchDidSucceed({ response: own })).resolves.toBe(own);
  });
});
