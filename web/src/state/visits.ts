import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type CreateVisitRequest,
  type UpdateVisitRequest,
  type Visit,
  type VisitListResponse,
} from "../api/client";
import { shopKeys } from "./shops";

export type StayDuration = NonNullable<Visit["stay_duration"]>;

export const STAY_DURATION_OPTIONS: readonly StayDuration[] = [
  "grab_and_go",
  "short",
  "extended",
];

export const STAY_DURATION_LABELS: Record<StayDuration, string> = {
  grab_and_go: "Grab & Go",
  short: "Short stay",
  extended: "Extended stay",
};

export const visitKeys = {
  all: ["visits"] as const,
  mine: () => ["visits", "mine"] as const,
  shop: (shopId: string) => ["visits", "shop", shopId] as const,
};

export function formatVisitTimestamp(iso: string, timezone?: string | null): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  try {
    return new Intl.DateTimeFormat(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: timezone || undefined,
    }).format(date);
  } catch {
    return new Intl.DateTimeFormat(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
    }).format(date);
  }
}

export function toLocalDateTimeInput(date: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(
    date.getHours(),
  )}:${pad(date.getMinutes())}`;
}

export function fromLocalDateTimeInput(value: string): string | null {
  if (!value.trim()) {
    return null;
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return null;
  }
  return date.toISOString();
}

export function useShopVisitsInfiniteQuery(shopId: string | undefined, limit = 15) {
  return useInfiniteQuery<VisitListResponse, Error>({
    queryKey: visitKeys.shop(shopId ?? ""),
    enabled: Boolean(shopId),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const query: { limit: number; cursor?: string } = { limit };
      if (typeof pageParam === "string" && pageParam.length > 0) {
        query.cursor = pageParam;
      }
      const { data, error, response } = await apiClient.GET("/shops/{shopId}/visits", {
        params: { path: { shopId: shopId! }, query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load visits.", response.status);
      }
      return data;
    },
    getNextPageParam: (lastPage) => lastPage.page.next_cursor ?? undefined,
  });
}

export function useMyVisitsInfiniteQuery(limit = 25) {
  return useInfiniteQuery<VisitListResponse, Error>({
    queryKey: visitKeys.mine(),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const query: { limit: number; cursor?: string } = { limit };
      if (typeof pageParam === "string" && pageParam.length > 0) {
        query.cursor = pageParam;
      }
      const { data, error, response } = await apiClient.GET("/visits", {
        params: { query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load visit diary.", response.status);
      }
      return data;
    },
    getNextPageParam: (lastPage) => lastPage.page.next_cursor ?? undefined,
  });
}

export function useCreateVisitMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<Visit, Error, CreateVisitRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/shops/{shopId}/visits", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to log visit.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: visitKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: visitKeys.mine() });
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export function useUpdateVisitMutation(shopId?: string) {
  const qc = useQueryClient();
  return useMutation<Visit, Error, { visitId: string; body: UpdateVisitRequest }>({
    mutationFn: async ({ visitId, body }) => {
      const { data, error, response } = await apiClient.PATCH("/visits/{visitId}", {
        params: { path: { visitId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update visit.", response.status);
      }
      return data;
    },
    onSuccess: (visit) => {
      const targetShopId = shopId ?? visit.shop_id;
      void qc.invalidateQueries({ queryKey: visitKeys.shop(targetShopId) });
      void qc.invalidateQueries({ queryKey: visitKeys.mine() });
      void qc.invalidateQueries({ queryKey: shopKeys.detail(targetShopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export function useDeleteVisitMutation(shopId?: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, { visitId: string; visitShopId?: string }>({
    mutationFn: async ({ visitId }) => {
      const { error, response } = await apiClient.DELETE("/visits/{visitId}", {
        params: { path: { visitId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete visit.", response.status);
      }
    },
    onSuccess: (_data, vars) => {
      const targetShopId = shopId ?? vars.visitShopId;
      if (targetShopId) {
        void qc.invalidateQueries({ queryKey: visitKeys.shop(targetShopId) });
        void qc.invalidateQueries({ queryKey: shopKeys.detail(targetShopId) });
      }
      void qc.invalidateQueries({ queryKey: visitKeys.mine() });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}
