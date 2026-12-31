import { useQueryClient } from "@tanstack/react-query";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { apiClient } from "../api/client";
import { useConnection, type Connection } from "./connection";
import { registerServiceWorker } from "./swRegister";

const RETRY_INTERVAL_MS = 15_000;

/** `unsupported` covers old browsers and pages served without HTTPS, where service workers are off. */
export type OfflineSupport = "unsupported" | "preparing" | "ready" | "failed";

export interface PwaState {
  connection: Connection;
  retryConnection: () => Promise<void> | void;
  offlineSupport: OfflineSupport;
  updateReady: boolean;
  applyUpdate: () => void;
  dismissUpdate: () => void;
  installed: boolean;
  canInstall: boolean;
  install: () => Promise<void>;
}

export const DEFAULT_PWA: PwaState = {
  connection: "online",
  retryConnection: () => undefined,
  offlineSupport: "unsupported",
  updateReady: false,
  applyUpdate: () => undefined,
  dismissUpdate: () => undefined,
  installed: false,
  canInstall: false,
  install: async () => undefined,
};

export const PwaContext = createContext<PwaState>(DEFAULT_PWA);

export function usePwa(): PwaState {
  return useContext(PwaContext);
}

/** Chromium only, and missing from the DOM types. */
interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<unknown>;
}

function isRunningInstalled(): boolean {
  const iosStandalone = (navigator as Navigator & { standalone?: boolean }).standalone === true;
  return iosStandalone || (window.matchMedia?.("(display-mode: standalone)").matches ?? false);
}

export function PwaProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const connection = useConnection();
  const [offlineSupport, setOfflineSupport] = useState<OfflineSupport>(() =>
    "serviceWorker" in navigator ? "preparing" : "unsupported",
  );
  const [updateReady, setUpdateReady] = useState(false);
  const [installed, setInstalled] = useState(isRunningInstalled);
  const [installPrompt, setInstallPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const applyUpdateRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    // Registering twice (StrictMode) would announce every update twice.
    if (applyUpdateRef.current) {
      return;
    }
    applyUpdateRef.current = registerServiceWorker({
      onUpdateReady: () => setUpdateReady(true),
      onOfflineReady: () => setOfflineSupport("ready"),
      onError: () => setOfflineSupport("failed"),
    });
  }, []);

  useEffect(() => {
    function handlePrompt(event: Event) {
      event.preventDefault();
      setInstallPrompt(event as BeforeInstallPromptEvent);
    }
    function handleInstalled() {
      setInstallPrompt(null);
      setInstalled(true);
    }
    window.addEventListener("beforeinstallprompt", handlePrompt);
    window.addEventListener("appinstalled", handleInstalled);
    return () => {
      window.removeEventListener("beforeinstallprompt", handlePrompt);
      window.removeEventListener("appinstalled", handleInstalled);
    };
  }, []);

  const retryConnection = useCallback(async () => {
    // The API client records whether the server answered; the answer itself doesn't matter.
    await apiClient.GET("/health").catch(() => undefined);
  }, []);

  useEffect(() => {
    if (connection !== "unreachable") {
      return;
    }
    function retryIfVisible() {
      if (document.visibilityState === "visible") {
        void retryConnection();
      }
    }
    retryIfVisible();
    const timer = window.setInterval(retryIfVisible, RETRY_INTERVAL_MS);
    document.addEventListener("visibilitychange", retryIfVisible);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", retryIfVisible);
    };
  }, [connection, retryConnection]);

  const lastConnection = useRef(connection);
  useEffect(() => {
    if (connection === "online" && lastConnection.current !== "online") {
      // Whatever is on screen may be a saved copy.
      void qc.invalidateQueries();
    }
    lastConnection.current = connection;
  }, [connection, qc]);

  const install = useCallback(async () => {
    if (!installPrompt) {
      return;
    }
    // A prompt works once; the browser sends a new event if it can be offered again.
    setInstallPrompt(null);
    await installPrompt.prompt();
  }, [installPrompt]);

  const value = useMemo<PwaState>(
    () => ({
      connection,
      retryConnection,
      offlineSupport,
      updateReady,
      applyUpdate: () => applyUpdateRef.current?.(),
      dismissUpdate: () => setUpdateReady(false),
      installed,
      canInstall: installPrompt !== null,
      install,
    }),
    [connection, retryConnection, offlineSupport, updateReady, installed, installPrompt, install],
  );

  return <PwaContext.Provider value={value}>{children}</PwaContext.Provider>;
}
