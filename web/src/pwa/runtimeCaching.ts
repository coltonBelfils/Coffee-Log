// What the service worker keeps for offline reading, and what it never keeps.
//
// vite.config.ts hands these rules to Workbox, which copies each function's source text into sw.js.
// So every function here must stand alone: no imports, no outer variables. Keep literals inside them
// in step with the exported constants (runtimeCaching.test.ts runs the source text to check).
import type { VitePWAOptions } from "vite-plugin-pwa";

type RuntimeCaching = NonNullable<NonNullable<VitePWAOptions["workbox"]>["runtimeCaching"]>;

/** Every cache holding a person's data starts with this, so signing out can find and delete them all. */
export const OFFLINE_CACHE_PREFIX = "coffeelog-offline-";

/** Set (to the time it was saved) on answers that come from a saved copy rather than the server. */
export const OFFLINE_COPY_HEADER = "X-Offline-Copy";

const DAY = 24 * 60 * 60;

/** Prepares an API answer for saving. Detail pages embed the owner's private note, which never goes to disk. */
const readsPlugin = {
  // A reverse proxy answering for a stopped server is the same to the reader as no connection.
  // The server's own errors are problem+json and pass through.
  fetchDidSucceed: async ({ response }: { response: Response }) => {
    const type = response.headers.get("Content-Type") ?? "";
    if ([502, 503, 504].includes(response.status) && !type.includes("application/problem+json")) {
      throw new Error("Server unreachable");
    }
    return response;
  },
  cacheWillUpdate: async ({ response }: { response: Response }) => {
    const type = response.headers.get("Content-Type") ?? "";
    if (response.status !== 200 || !type.includes("application/json")) {
      return null;
    }
    const body: unknown = JSON.parse(await response.clone().text(), (_key, value: unknown) =>
      value && typeof value === "object" && "my_note" in value
        ? Object.assign(value, { my_note: null, my_note_withheld: true })
        : value,
    );
    return new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json", "X-Offline-Copy": new Date().toISOString() },
    });
  },
};

/** Origins of the configured map styles, so self-hosted maps work offline too. */
export function mapOriginsFrom(styleUrls: Array<string | undefined>): string[] {
  const origins = styleUrls.flatMap((url) => (url && URL.canParse(url) ? [new URL(url).origin] : []));
  return [...new Set(origins)];
}

export function buildRuntimeCaching({ mapOrigins }: { mapOrigins: string[] }): RuntimeCaching {
  const escaped = mapOrigins.map((origin) => origin.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  return [
    // First match wins: sign-in and private notes always go straight to the server.
    {
      urlPattern: ({ url, sameOrigin }) =>
        sameOrigin && /^\/api\/v1\/(auth|notes)\//.test(url.pathname),
      handler: "NetworkOnly",
    },
    {
      urlPattern: ({ url, sameOrigin }) =>
        sameOrigin && /^\/api\/v1\/photos\/[^/]+\/(file|thumb)$/.test(url.pathname),
      handler: "StaleWhileRevalidate",
      options: {
        cacheName: `${OFFLINE_CACHE_PREFIX}photos`,
        cacheableResponse: { statuses: [200] },
        expiration: { maxEntries: 200, maxAgeSeconds: 30 * DAY, purgeOnQuotaError: true },
      },
    },
    // Searches are left out: an old result list isn't useful, and what someone typed shouldn't be stored.
    {
      urlPattern: ({ url, sameOrigin }) =>
        sameOrigin &&
        /^\/api\/v1\/(?!search|places\/)/.test(url.pathname) &&
        !url.searchParams.has("q"),
      handler: "NetworkFirst",
      options: {
        cacheName: `${OFFLINE_CACHE_PREFIX}reads`,
        networkTimeoutSeconds: 10,
        plugins: [readsPlugin],
        expiration: { maxEntries: 400, maxAgeSeconds: 30 * DAY, purgeOnQuotaError: true },
      },
    },
    ...(escaped.length > 0
      ? ([
          {
            urlPattern: new RegExp(`^(${escaped.join("|")})/`),
            handler: "StaleWhileRevalidate",
            options: {
              cacheName: `${OFFLINE_CACHE_PREFIX}map`,
              cacheableResponse: { statuses: [200] },
              expiration: { maxEntries: 500, maxAgeSeconds: 14 * DAY, purgeOnQuotaError: true },
            },
          },
        ] satisfies RuntimeCaching)
      : []),
  ];
}
