import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiBaseUrl,
  apiClient,
  toApiError,
  type Photo,
  type PhotoCategory,
  type Shop,
  type ShopDetailResponse,
  type ShopHoursInterval,
  type ShopListResponse,
  type ShopReview,
  type ShopReviewListResponse,
  type StayFormat,
  type UpsertShopReviewRequest,
  type Visibility,
} from "../api/client";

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
  detail: (shopId: string) => ["shops", "detail", shopId] as const,
  reviews: (shopId: string) => ["shops", "reviews", shopId] as const,
};

export const STAY_FORMAT_LABELS: Record<StayFormat, string> = {
  grab_and_go: "Grab & Go",
  quick_stop: "Quick Stop",
  extended_stay: "Extended Stay",
};

export const STAY_FORMAT_DESCRIPTIONS: Record<StayFormat, string> = {
  grab_and_go: "Walk-up or quick takeaway",
  quick_stop: "Counter or limited perches",
  extended_stay: "Built to sit and linger",
};

export const STAY_FORMAT_OPTIONS: StayFormat[] = ["grab_and_go", "quick_stop", "extended_stay"];

export const SHOP_PHOTO_CATEGORIES: readonly PhotoCategory[] = [
  "exterior",
  "interior",
  "seating",
  "drink",
  "food",
  "menu",
  "equipment",
  "bean_bag",
  "roast",
];

export const PHOTO_CATEGORY_LABELS: Record<PhotoCategory, string> = {
  exterior: "Exterior",
  interior: "Interior",
  seating: "Seating",
  drink: "Drink",
  food: "Food",
  menu: "Menu",
  equipment: "Equipment",
  bean_bag: "Bean bag",
  roast: "Roast",
};

export const MAX_PHOTO_BYTES = 15 * 1024 * 1024;

export const DAY_NAMES = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
] as const;

export const WEEKDAY_ORDER = [1, 2, 3, 4, 5, 6, 0] as const;

const WEEKDAY_SHORT_TO_INDEX: Record<string, number> = {
  Sun: 0,
  Mon: 1,
  Tue: 2,
  Wed: 3,
  Thu: 4,
  Fri: 5,
  Sat: 6,
};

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

export function useShopDetailQuery(shopId: string | undefined) {
  return useQuery<ShopDetailResponse, Error>({
    queryKey: shopKeys.detail(shopId ?? ""),
    enabled: Boolean(shopId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/shops/{shopId}", {
        params: { path: { shopId: shopId! } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load shop.", response.status);
      }
      return data;
    },
  });
}

export function useShopReviewsQuery(shopId: string | undefined, enabled: boolean) {
  return useQuery<ShopReviewListResponse, Error>({
    queryKey: shopKeys.reviews(shopId ?? ""),
    enabled: Boolean(shopId) && enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/shops/{shopId}/reviews", {
        params: {
          path: { shopId: shopId! },
          query: { limit: 50 },
        },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load shop reviews.", response.status);
      }
      return data;
    },
  });
}

export function useUpsertShopReviewMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<ShopReview, Error, UpsertShopReviewRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PUT("/shops/{shopId}/reviews/me", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to save review.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.reviews(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export function useDeleteShopReviewMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      const { error, response } = await apiClient.DELETE("/shops/{shopId}/reviews/me", {
        params: { path: { shopId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete review.", response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.reviews(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export interface UploadShopPhotoInput {
  file: File;
  category: PhotoCategory;
  caption?: string;
  visibility?: Visibility;
}

export function useUploadPhotoMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<Photo, Error, UploadShopPhotoInput>({
    mutationFn: async ({ file, category, caption, visibility }) => {
      const formData = new FormData();
      formData.append("file", file);
      formData.append("target_type", "shop");
      formData.append("target_id", shopId);
      formData.append("category", category);
      const trimmedCaption = caption?.trim();
      if (trimmedCaption) {
        formData.append("caption", trimmedCaption);
      }
      formData.append("visibility", visibility ?? "public");

      const response = await globalThis.fetch(`${apiBaseUrl}/photos`, {
        method: "POST",
        credentials: "include",
        body: formData,
      });

      let parsed: unknown = null;
      try {
        parsed = await response.json();
      } catch {
        parsed = null;
      }

      if (!response.ok) {
        throw toApiError(parsed ?? "Failed to upload photo.", response.status);
      }
      return parsed as Photo;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
    },
  });
}

export function useDeletePhotoMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, { photoId: string }>({
    mutationFn: async ({ photoId }) => {
      const { error, response } = await apiClient.DELETE("/photos/{photoId}", {
        params: { path: { photoId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete photo.", response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
    },
  });
}

export function formatMinuteOfDay(minute: number): string {
  const wrapped = ((Math.floor(minute) % 1440) + 1440) % 1440;
  const hour24 = Math.floor(wrapped / 60);
  const mins = wrapped % 60;
  const period = hour24 >= 12 ? "PM" : "AM";
  const hour12 = hour24 % 12 === 0 ? 12 : hour24 % 12;
  return `${hour12}:${String(mins).padStart(2, "0")} ${period}`;
}

export function formatHoursInterval(interval: ShopHoursInterval): string {
  if (interval.open_minute === 0 && interval.close_minute === 1440) {
    return "Open 24 hours";
  }
  return `${formatMinuteOfDay(interval.open_minute)} – ${formatMinuteOfDay(interval.close_minute)}`;
}

export function groupWeeklyHours(
  intervals: ShopHoursInterval[] | undefined,
): Array<{ day: number; label: string; intervals: ShopHoursInterval[] }> {
  const byDay = new Map<number, ShopHoursInterval[]>();
  for (const interval of intervals ?? []) {
    const existing = byDay.get(interval.day_of_week) ?? [];
    existing.push(interval);
    byDay.set(interval.day_of_week, existing);
  }
  return WEEKDAY_ORDER.map((day) => {
    const dayIntervals = (byDay.get(day) ?? []).slice().sort((a, b) => a.open_minute - b.open_minute);
    return {
      day,
      label: DAY_NAMES[day]!,
      intervals: dayIntervals,
    };
  });
}

export function getCurrentDayInTimezone(
  timezone: string | null | undefined,
  now: Date = new Date(),
): number | null {
  try {
    const formatter = new Intl.DateTimeFormat("en-US", {
      weekday: "short",
      timeZone: timezone || undefined,
    });
    const short = formatter.format(now);
    return WEEKDAY_SHORT_TO_INDEX[short] ?? null;
  } catch {
    return null;
  }
}
