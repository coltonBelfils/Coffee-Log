/// <reference types="vitest/config" />
import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";
import { VitePWA } from "vite-plugin-pwa";
import { buildRuntimeCaching, mapOriginsFrom } from "./src/pwa/runtimeCaching";

const SHORTCUT_ICON = { src: "/pwa-192x192.png", sizes: "192x192", type: "image/png" };
const DEFAULT_MAP_ORIGIN = "https://tiles.openfreemap.org";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd());
  const styleUrls = [env.VITE_MAP_STYLE_LIGHT, env.VITE_MAP_STYLE_DARK].map((url) => url || DEFAULT_MAP_ORIGIN);
  return {
    plugins: [
      react(),
      VitePWA({
        // Ask before switching versions: an automatic reload would throw away a half-written review.
        registerType: "prompt",
        includeAssets: ["icon.svg", "apple-touch-icon.png"],
        manifest: {
          id: "/",
          lang: "en",
          name: "Coffee Log",
          short_name: "Coffee Log",
          description: "Catalog and review coffee shops, roasters, beans, and offerings.",
          theme_color: "#f6f4ef",
          background_color: "#f6f4ef",
          display: "standalone",
          start_url: "/",
          scope: "/",
          categories: ["food", "lifestyle"],
          icons: [
            { src: "/icon.svg", sizes: "any", type: "image/svg+xml", purpose: "any" },
            { src: "/pwa-192x192.png", sizes: "192x192", type: "image/png", purpose: "any" },
            { src: "/pwa-512x512.png", sizes: "512x512", type: "image/png", purpose: "any" },
            { src: "/pwa-maskable-512x512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
          ],
          shortcuts: [
            { name: "Add a coffee shop", short_name: "Add shop", url: "/shops/new", icons: [SHORTCUT_ICON] },
            { name: "Visit diary", short_name: "Visits", url: "/visits", icons: [SHORTCUT_ICON] },
            { name: "Beans library", short_name: "Beans", url: "/beans", icons: [SHORTCUT_ICON] },
            { name: "Lists", url: "/lists", icons: [SHORTCUT_ICON] },
          ],
        },
        workbox: {
          navigateFallbackDenylist: [/^\/api\//],
          // Start saving pages for offline from the first visit, not the second.
          clientsClaim: true,
          cleanupOutdatedCaches: true,
          runtimeCaching: buildRuntimeCaching({ mapOrigins: mapOriginsFrom(styleUrls) }),
          maximumFileSizeToCacheInBytes: 4 * 1024 * 1024,
        },
      }),
    ],
    // MapLibre starts its worker as a module.
    worker: { format: "es" },
    build: {
      // Same as tsconfig. Vite's older default rewrites MapLibre's worker into code that throws
      // "e is not defined", which leaves the map blank.
      target: "es2022",
      rollupOptions: {
        output: {
          manualChunks: {
            maplibre: ["maplibre-gl"],
          },
        },
      },
    },
    server: {
      proxy: {
        "/api": {
          target: "http://127.0.0.1:8080",
          changeOrigin: true,
        },
      },
    },
    test: {
      environment: "jsdom",
      globals: true,
      setupFiles: "./src/test/setup.ts",
    },
  };
});
