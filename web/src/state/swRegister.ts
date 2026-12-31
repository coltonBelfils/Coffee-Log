import { registerSW } from "virtual:pwa-register";

const UPDATE_CHECK_INTERVAL_MS = 60 * 60 * 1000;

export interface ServiceWorkerCallbacks {
  onUpdateReady: () => void;
  onOfflineReady: () => void;
  onError: () => void;
}

/** Registers the service worker. The returned function switches to a waiting new version and reloads. */
export function registerServiceWorker(callbacks: ServiceWorkerCallbacks): () => void {
  const update = registerSW({
    immediate: true,
    onNeedRefresh: callbacks.onUpdateReady,
    onOfflineReady: callbacks.onOfflineReady,
    onRegisterError: callbacks.onError,
    onRegisteredSW: (_url, registration) => {
      if (!registration) {
        return;
      }
      if (registration.active) {
        callbacks.onOfflineReady();
      }
      // An installed app can stay open for days without a page load, which is when browsers check.
      let lastCheck = Date.now();
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible" && Date.now() - lastCheck > UPDATE_CHECK_INTERVAL_MS) {
          lastCheck = Date.now();
          registration.update().catch(() => undefined);
        }
      });
    },
  });
  return () => void update();
}
