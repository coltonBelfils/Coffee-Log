import type { AuthStatus, User } from "../api/client";
import { OFFLINE_CACHE_PREFIX } from "../pwa/runtimeCaching";

const SESSION_KEY = "coffeelog.session";

/** Who was last signed in, so the app can open without a connection. It holds no credentials. */
export interface RememberedSession {
  user: User;
  status: AuthStatus;
}

export function readRememberedSession(): RememberedSession | null {
  try {
    const parsed = JSON.parse(window.localStorage.getItem(SESSION_KEY) ?? "null") as RememberedSession | null;
    return parsed?.user?.id && parsed.status ? parsed : null;
  } catch {
    return null;
  }
}

export function rememberSession(session: RememberedSession): void {
  try {
    window.localStorage.setItem(SESSION_KEY, JSON.stringify(session));
  } catch {
    // Storage is full or blocked: the app still works, it just can't open offline.
  }
}

export function forgetSession(): void {
  try {
    window.localStorage.removeItem(SESSION_KEY);
  } catch {
    // Storage is blocked, so nothing was stored.
  }
}

/** Deletes everything the service worker saved for reading offline. The app's own files stay. */
export async function purgeOfflineCaches(): Promise<void> {
  if (!("caches" in window)) {
    return;
  }
  const names = await window.caches.keys();
  await Promise.all(
    names.filter((name) => name.startsWith(OFFLINE_CACHE_PREFIX)).map((name) => window.caches.delete(name)),
  );
}
