import { useInfiniteQuery } from "@tanstack/react-query";
import { apiClient, toApiError, type Shop, type ShopListResponse, type StayFormat } from "../api/client";

export interface ShopFilters {
  q?: string;
  open_now?: boolean;
  stay_format?: StayFormat;
  has_wifi?: boolean;
  has_outdoor_seating?: boolean;
  city?: string;
}

export const shopKeys = {
  all: ["shops"] as const,
  list: (filters: ShopFilters) => ["shops", "list", filters] as const,
};

export const STAY_FORMAT_LABELS: Record<StayFormat, string> = {
  grab_and_go: "Grab & Go",
  quick_stop: "Quick Stop",
  extended_stay: "Extended Stay",
};

export const STAY_FORMAT_OPTIONS: StayFormat[] = ["grab_and_go", "quick_stop", "extended_stay"];

export function isStayFormat(value: string | null | undefined): value is StayFormat {
  return value === "grab_and_go" || value === "quick_stop" || value === "extended_stay";
}

export function useShopsInfiniteQuery(filters: ShopFilters, limit = 25) {
  return useInfiniteQuery<ShopListResponse, Error>({
    queryKey: shopKeys.list(filters),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      const query: {
        limit: number;
        cursor?: string;
        q?: string;
        open_now?: boolean;
        stay_format?: StayFormat;
        has_wifi?: boolean;
        has_outdoor_seating?: boolean;
        city?: string;
      } = { limit };

      if (typeof pageParam === "string" && pageParam.length > 0) {
        query.cursor = pageParam;
      }
      if (filters.q && filters.q.trim().length > 0) {
        query.q = filters.q.trim();
      }
      if (filters.open_now === true) {
        query.open_now = true;
      }
      if (filters.stay_format) {
        query.stay_format = filters.stay_format;
      }
      if (filters.has_wifi === true) {
        query.has_wifi = true;
      }
      if (filters.has_outdoor_seating === true) {
        query.has_outdoor_seating = true;
      }
      if (filters.city && filters.city.trim().length > 0) {
        query.city = filters.city.trim();
      }

      const { data, error, response } = await apiClient.GET("/shops", {
        params: { query },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load coffee shops.", response.status);
      }
      return data;
    },
    getNextPageParam: (lastPage) => lastPage.page.next_cursor ?? undefined,
  });
}

export function formatShopLocation(shop: Shop): string | null {
  const parts = [shop.neighborhood, shop.city].filter(
    (part): part is string => typeof part === "string" && part.trim().length > 0,
  );
  if (parts.length > 0) {
    return parts.join(", ");
  }
  const fallback = [shop.address_line1, shop.region].filter(
    (part): part is string => typeof part === "string" && part.trim().length > 0,
  );
  return fallback.length > 0 ? fallback.join(", ") : null;
}

export function formatOpenStatus(shop: Shop): {
  label: string;
  tone: "positive" | "negative" | "neutral";
} {
  switch (shop.status) {
    case "temporarily_closed":
      return { label: "Temporarily closed", tone: "negative" };
    case "permanently_closed":
      return { label: "Permanently closed", tone: "negative" };
    case "opening_soon":
      return { label: "Opening soon", tone: "neutral" };
    default:
      break;
  }
  if (shop.open_now === true) {
    return { label: "Open now", tone: "positive" };
  }
  if (shop.open_now === false) {
    return { label: "Closed", tone: "negative" };
  }
  return { label: "Hours not set", tone: "neutral" };
}
