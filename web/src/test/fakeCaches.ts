import { vi } from "vitest";

/** jsdom has no Cache Storage. This keeps only what the purge code needs: named caches. */
export function stubCaches(names: string[]) {
  const store = new Set(names);
  vi.stubGlobal("caches", {
    keys: async () => [...store],
    delete: async (name: string) => store.delete(name),
  });
  return { names: () => [...store].sort() };
}
