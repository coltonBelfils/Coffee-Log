import { useSyncExternalStore } from "react";

/**
 * - `offline`: the device has no network.
 * - `unreachable`: the device has a network, but the server isn't answering.
 */
export type Connection = "online" | "offline" | "unreachable";

let serverReachable = navigator.onLine;
const listeners = new Set<() => void>();

function emit() {
  listeners.forEach((listener) => listener());
}

/** Called by the API client after every request, so the app learns from real traffic. */
export function reportServerReachable(reachable: boolean): void {
  if (serverReachable !== reachable) {
    serverReachable = reachable;
    emit();
  }
}

export function getConnection(): Connection {
  if (!navigator.onLine) {
    return "offline";
  }
  return serverReachable ? "online" : "unreachable";
}

// Rejoining a network says nothing about the server, so it stays unreachable until it answers.
window.addEventListener("offline", () => {
  serverReachable = false;
  emit();
});
window.addEventListener("online", emit);

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useConnection(): Connection {
  return useSyncExternalStore(subscribe, getConnection);
}
