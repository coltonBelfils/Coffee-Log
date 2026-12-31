import { QueryClient } from "@tanstack/react-query";
import { ApiProblemError, UnreachableError } from "../api/client";

function shouldRetry(failureCount: number, error: Error): boolean {
  if (error instanceof UnreachableError || (error instanceof ApiProblemError && error.status < 500)) {
    return false;
  }
  return failureCount < 2;
}

export function createAppQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: shouldRetry,
        // Ask even when offline: the service worker may have a saved copy. This setting turns
        // refetching on reconnect off unless it is asked for.
        networkMode: "always",
        refetchOnReconnect: true,
      },
      // Fail straight away offline instead of waiting silently for a connection.
      mutations: { networkMode: "always" },
    },
  });
}
