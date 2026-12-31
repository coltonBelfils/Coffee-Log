import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type Bean,
  type BeanDetailResponse,
  type BeanListResponse,
  type BeanReview,
  type BeanReviewListResponse,
  type BeanStatus,
  type CreateBeanRequest,
  type CreateRoasterRequest,
  type ProcessingMethod,
  type Roaster,
  type RoasterDetailResponse,
  type RoasterListResponse,
  type RoastLevel,
  type RoastStyle,
  type ShopBean,
  type ShopBeanListResponse,
  type UpdateBeanRequest,
  type UpdateRoasterRequest,
  type UpdateShopBeanRequest,
  type UpsertBeanReviewRequest,
  type UpsertShopBeanRequest,
} from "../api/client";

export interface BeanFilters {
  q?: string;
  roaster_id?: string;
  roast_level?: RoastLevel;
  roast_style?: RoastStyle;
  processing_method?: ProcessingMethod;
  status?: BeanStatus;
  is_decaf?: boolean;
  is_blend?: boolean;
  origin_country?: string;
  tasting_note?: string;
}

export const ROAST_LEVEL_OPTIONS: readonly RoastLevel[] = [
  "light",
  "medium_light",
  "medium",
  "medium_dark",
  "dark",
];

export const ROAST_LEVEL_LABELS: Record<RoastLevel, string> = {
  light: "Light",
  medium_light: "Medium-light",
  medium: "Medium",
  medium_dark: "Medium-dark",
  dark: "Dark",
};

export const ROAST_STYLE_OPTIONS: readonly RoastStyle[] = ["filter", "espresso", "omni"];

export const ROAST_STYLE_LABELS: Record<RoastStyle, string> = {
  filter: "Filter",
  espresso: "Espresso",
  omni: "Omni",
};

export const PROCESSING_METHOD_OPTIONS: readonly ProcessingMethod[] = [
  "washed",
  "natural",
  "honey",
  "anaerobic",
  "co_ferment",
  "other",
];

export const PROCESSING_METHOD_LABELS: Record<ProcessingMethod, string> = {
  washed: "Washed",
  natural: "Natural",
  honey: "Honey",
  anaerobic: "Anaerobic",
  co_ferment: "Co-ferment",
  other: "Other",
};

export const BEAN_STATUS_OPTIONS: readonly BeanStatus[] = ["in_stock", "seasonal", "retired"];

export const BEAN_STATUS_LABELS: Record<BeanStatus, string> = {
  in_stock: "In stock",
  seasonal: "Seasonal",
  retired: "Retired",
};

export type ShopBeanAvailability = ShopBean["availability"];

export const SHOP_BEAN_AVAILABILITY_OPTIONS: readonly ShopBeanAvailability[] = [
  "both",
  "on_bar",
  "retail_bag",
  "past",
];

export const SHOP_BEAN_AVAILABILITY_LABELS: Record<ShopBeanAvailability, string> = {
  both: "On bar & retail bag",
  on_bar: "On bar",
  retail_bag: "Retail bag",
  past: "Previously carried",
};

export const roasterKeys = {
  all: ["roasters"] as const,
  list: (q?: string) => ["roasters", "list", q ?? ""] as const,
  detail: (roasterId: string) => ["roasters", "detail", roasterId] as const,
};

export const beanKeys = {
  all: ["beans"] as const,
  list: (filters: BeanFilters) => ["beans", "list", filters] as const,
  detail: (beanId: string) => ["beans", "detail", beanId] as const,
  reviews: (beanId: string) => ["beans", "reviews", beanId] as const,
};

export const shopBeanKeys = {
  shop: (shopId: string) => ["shop-beans", shopId] as const,
};

export function useRoastersQuery(options?: { limit?: number; q?: string; retry?: boolean }) {
  const limit = options?.limit ?? 100;
  const q = options?.q;
  return useQuery<RoasterListResponse, Error>({
    queryKey: roasterKeys.list(q),
    retry: options?.retry ?? false,
    queryFn: async () => {
      const query: { limit: number; q?: string } = { limit };
      if (q && q.trim()) {
        query.q = q.trim();
      }
      const { data, error, response } = await apiClient.GET("/roasters", {
        params: { query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load roasters.", response.status);
      }
      return data;
    },
  });
}

export function useRoastersInfiniteQuery(q?: string, limit = 25) {
  return useInfiniteQuery<RoasterListResponse, Error>({
    queryKey: ["roasters", "infinite", q ?? ""] as const,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const query: { limit: number; cursor?: string; q?: string } = { limit };
      if (typeof pageParam === "string" && pageParam.length > 0) {
        query.cursor = pageParam;
      }
      if (q && q.trim()) {
        query.q = q.trim();
      }
      const { data, error, response } = await apiClient.GET("/roasters", {
        params: { query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load roasters.", response.status);
      }
      return data;
    },
    getNextPageParam: (lastPage) => lastPage.page.next_cursor ?? undefined,
  });
}

export function useRoasterDetailQuery(roasterId: string | undefined) {
  return useQuery<RoasterDetailResponse, Error>({
    queryKey: roasterKeys.detail(roasterId ?? ""),
    enabled: Boolean(roasterId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/roasters/{roasterId}", {
        params: { path: { roasterId: roasterId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load roaster.", response.status);
      }
      return data;
    },
  });
}

export function useCreateRoasterMutation() {
  const qc = useQueryClient();
  return useMutation<Roaster, Error, CreateRoasterRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/roasters", { body });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to create roaster.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: roasterKeys.all });
    },
  });
}

export function useUpdateRoasterMutation(roasterId: string) {
  const qc = useQueryClient();
  return useMutation<Roaster, Error, UpdateRoasterRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PATCH("/roasters/{roasterId}", {
        params: { path: { roasterId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update roaster.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: roasterKeys.all });
      void qc.invalidateQueries({ queryKey: roasterKeys.detail(roasterId) });
      void qc.invalidateQueries({ queryKey: beanKeys.all });
    },
  });
}

export function useBeansInfiniteQuery(filters: BeanFilters, limit = 25, enabled = true) {
  return useInfiniteQuery<BeanListResponse, Error>({
    queryKey: beanKeys.list(filters),
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const query: {
        limit: number;
        cursor?: string;
        q?: string;
        roaster_id?: string;
        roast_level?: RoastLevel;
        roast_style?: RoastStyle;
        processing_method?: ProcessingMethod;
        status?: BeanStatus;
        is_decaf?: boolean;
        is_blend?: boolean;
        origin_country?: string;
        tasting_note?: string;
      } = { limit };
      if (typeof pageParam === "string" && pageParam.length > 0) {
        query.cursor = pageParam;
      }
      if (filters.q?.trim()) {
        query.q = filters.q.trim();
      }
      if (filters.roaster_id?.trim()) {
        query.roaster_id = filters.roaster_id.trim();
      }
      if (filters.roast_level) {
        query.roast_level = filters.roast_level;
      }
      if (filters.roast_style) {
        query.roast_style = filters.roast_style;
      }
      if (filters.processing_method) {
        query.processing_method = filters.processing_method;
      }
      if (filters.status) {
        query.status = filters.status;
      }
      if (typeof filters.is_decaf === "boolean") {
        query.is_decaf = filters.is_decaf;
      }
      if (typeof filters.is_blend === "boolean") {
        query.is_blend = filters.is_blend;
      }
      if (filters.origin_country?.trim()) {
        query.origin_country = filters.origin_country.trim();
      }
      if (filters.tasting_note?.trim()) {
        query.tasting_note = filters.tasting_note.trim();
      }

      const { data, error, response } = await apiClient.GET("/beans", {
        params: { query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load beans.", response.status);
      }
      return data;
    },
    getNextPageParam: (lastPage) => lastPage.page.next_cursor ?? undefined,
  });
}

export function useBeanDetailQuery(beanId: string | undefined) {
  return useQuery<BeanDetailResponse, Error>({
    queryKey: beanKeys.detail(beanId ?? ""),
    enabled: Boolean(beanId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/beans/{beanId}", {
        params: { path: { beanId: beanId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load bean.", response.status);
      }
      return data;
    },
  });
}

export function useCreateBeanMutation() {
  const qc = useQueryClient();
  return useMutation<Bean, Error, CreateBeanRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/beans", { body });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to create bean.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: beanKeys.all });
    },
  });
}

export function useUpdateBeanMutation(beanId: string) {
  const qc = useQueryClient();
  return useMutation<Bean, Error, UpdateBeanRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PATCH("/beans/{beanId}", {
        params: { path: { beanId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update bean.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: beanKeys.all });
      void qc.invalidateQueries({ queryKey: beanKeys.detail(beanId) });
    },
  });
}

export function useBeanReviewsQuery(beanId: string | undefined, enabled: boolean) {
  return useQuery<BeanReviewListResponse, Error>({
    queryKey: beanKeys.reviews(beanId ?? ""),
    enabled: Boolean(beanId) && enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/beans/{beanId}/reviews", {
        params: {
          path: { beanId: beanId! },
          query: { limit: 50 },
        },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load bean reviews.", response.status);
      }
      return data;
    },
  });
}

export function useUpsertBeanReviewMutation(beanId: string) {
  const qc = useQueryClient();
  return useMutation<BeanReview, Error, UpsertBeanReviewRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PUT("/beans/{beanId}/reviews/me", {
        params: { path: { beanId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to save bean review.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: beanKeys.detail(beanId) });
      void qc.invalidateQueries({ queryKey: beanKeys.reviews(beanId) });
    },
  });
}

export function useDeleteBeanReviewMutation(beanId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      const { error, response } = await apiClient.DELETE("/beans/{beanId}/reviews/me", {
        params: { path: { beanId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete bean review.", response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: beanKeys.detail(beanId) });
      void qc.invalidateQueries({ queryKey: beanKeys.reviews(beanId) });
    },
  });
}

export function useShopBeansQuery(shopId: string | undefined) {
  return useQuery<ShopBeanListResponse, Error>({
    queryKey: shopBeanKeys.shop(shopId ?? ""),
    enabled: Boolean(shopId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/shops/{shopId}/beans", {
        params: { path: { shopId: shopId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load shop beans.", response.status);
      }
      return data;
    },
  });
}

export function useLinkShopBeanMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<ShopBean, Error, UpsertShopBeanRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/shops/{shopId}/beans", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to link bean.", response.status);
      }
      return data;
    },
    onSuccess: (link) => {
      void qc.invalidateQueries({ queryKey: shopBeanKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: beanKeys.detail(link.bean_id) });
    },
  });
}

export function useUpdateShopBeanMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<ShopBean, Error, { beanId: string; body: UpdateShopBeanRequest }>({
    mutationFn: async ({ beanId, body }) => {
      const { data, error, response } = await apiClient.PUT("/shops/{shopId}/beans/{beanId}", {
        params: { path: { shopId, beanId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update shop bean.", response.status);
      }
      return data;
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: shopBeanKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: beanKeys.detail(vars.beanId) });
    },
  });
}

export function useRemoveShopBeanMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, { beanId: string }>({
    mutationFn: async ({ beanId }) => {
      const { error, response } = await apiClient.DELETE("/shops/{shopId}/beans/{beanId}", {
        params: { path: { shopId, beanId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to remove bean.", response.status);
      }
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: shopBeanKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: beanKeys.detail(vars.beanId) });
    },
  });
}
