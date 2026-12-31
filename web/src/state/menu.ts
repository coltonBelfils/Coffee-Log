import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type CreateMenuItemRequest,
  type MenuItem,
  type MenuItemDetailResponse,
  type MenuItemListResponse,
  type MenuItemReview,
  type MenuItemReviewListResponse,
  type UpdateMenuItemRequest,
  type UpsertMenuItemReviewRequest,
} from "../api/client";

export const MENU_CATEGORY_OPTIONS = [
  "espresso",
  "pour_over",
  "signature",
  "seasonal",
  "cold_drink",
  "tea_matcha",
  "pastry",
  "food",
  "other",
] as const;

export const MENU_CATEGORY_LABELS: Record<string, string> = {
  espresso: "Espresso",
  pour_over: "Pour-over",
  signature: "Signature",
  seasonal: "Seasonal",
  cold_drink: "Cold drink",
  tea_matcha: "Tea & matcha",
  pastry: "Pastry",
  food: "Food",
  other: "Other",
};

export type MenuAvailability = MenuItem["availability"];

export const MENU_AVAILABILITY_OPTIONS: readonly MenuAvailability[] = [
  "permanent",
  "seasonal",
  "discontinued",
];

export const MENU_AVAILABILITY_LABELS: Record<MenuAvailability, string> = {
  permanent: "Permanent",
  seasonal: "Seasonal",
  discontinued: "Discontinued",
};

export function formatMenuCategory(category: string): string {
  if (MENU_CATEGORY_LABELS[category]) {
    return MENU_CATEGORY_LABELS[category]!;
  }
  const spaced = category.replace(/[_-]+/g, " ").trim();
  return spaced ? spaced.charAt(0).toUpperCase() + spaced.slice(1) : category;
}

export function formatPriceCents(
  cents: number | null | undefined,
  currency: string | null | undefined,
): string | null {
  if (typeof cents !== "number" || !Number.isFinite(cents)) {
    return null;
  }
  const amount = cents / 100;
  const code = currency?.trim().toUpperCase() || "USD";
  try {
    return new Intl.NumberFormat(undefined, {
      style: "currency",
      currency: code,
    }).format(amount);
  } catch {
    return `${code} ${amount.toFixed(2)}`;
  }
}

export const menuKeys = {
  shop: (shopId: string) => ["menu", "shop", shopId] as const,
  detail: (itemId: string) => ["menu", "item", itemId] as const,
  /** Nested under the item, so anything that refreshes the item refreshes its reviews. */
  reviews: (itemId: string) => ["menu", "item", itemId, "reviews"] as const,
};

export function useShopMenuItemsQuery(shopId: string | undefined) {
  return useQuery<MenuItemListResponse, Error>({
    queryKey: menuKeys.shop(shopId ?? ""),
    enabled: Boolean(shopId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/shops/{shopId}/menu-items", {
        params: { path: { shopId: shopId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load menu items.", response.status);
      }
      return data;
    },
  });
}

export function useMenuItemDetailQuery(itemId: string | undefined, enabled = true) {
  return useQuery<MenuItemDetailResponse, Error>({
    queryKey: menuKeys.detail(itemId ?? ""),
    enabled: Boolean(itemId) && enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/menu-items/{itemId}", {
        params: { path: { itemId: itemId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load menu item.", response.status);
      }
      return data;
    },
  });
}

export function useMenuItemReviewsQuery(itemId: string, enabled: boolean) {
  return useQuery<MenuItemReviewListResponse, Error>({
    queryKey: menuKeys.reviews(itemId),
    enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/menu-items/{itemId}/reviews", {
        params: { path: { itemId }, query: { limit: 50 } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load menu item reviews.", response.status);
      }
      return data;
    },
  });
}

export function useCreateMenuItemMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<MenuItem, Error, CreateMenuItemRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/shops/{shopId}/menu-items", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to add menu item.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: menuKeys.shop(shopId) });
    },
  });
}

export function useUpdateMenuItemMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<MenuItem, Error, { itemId: string; body: UpdateMenuItemRequest }>({
    mutationFn: async ({ itemId, body }) => {
      const { data, error, response } = await apiClient.PATCH("/menu-items/{itemId}", {
        params: { path: { itemId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update menu item.", response.status);
      }
      return data;
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: menuKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: menuKeys.detail(vars.itemId) });
    },
  });
}

export function useDeleteMenuItemMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, { itemId: string }>({
    mutationFn: async ({ itemId }) => {
      const { error, response } = await apiClient.DELETE("/menu-items/{itemId}", {
        params: { path: { itemId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete menu item.", response.status);
      }
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: menuKeys.shop(shopId) });
      void qc.removeQueries({ queryKey: menuKeys.detail(vars.itemId) });
    },
  });
}

export function useUpsertMenuItemReviewMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<MenuItemReview, Error, { itemId: string; body: UpsertMenuItemReviewRequest }>({
    mutationFn: async ({ itemId, body }) => {
      const { data, error, response } = await apiClient.PUT("/menu-items/{itemId}/reviews/me", {
        params: { path: { itemId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to save menu item review.", response.status);
      }
      return data;
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: menuKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: menuKeys.detail(vars.itemId) });
    },
  });
}

export function useDeleteMenuItemReviewMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, { itemId: string }>({
    mutationFn: async ({ itemId }) => {
      const { error, response } = await apiClient.DELETE("/menu-items/{itemId}/reviews/me", {
        params: { path: { itemId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete menu item review.", response.status);
      }
    },
    onSuccess: (_data, vars) => {
      void qc.invalidateQueries({ queryKey: menuKeys.shop(shopId) });
      void qc.invalidateQueries({ queryKey: menuKeys.detail(vars.itemId) });
    },
  });
}
