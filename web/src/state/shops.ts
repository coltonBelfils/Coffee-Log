import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiBaseUrl,
  apiFetch,
  apiClient,
  toApiError,
  type CreateShopRequest,
  type Photo,
  type PhotoCategory,
  type PhotoTargetType,
  type PlaceCandidate,
  type PlaceDetail,
  type PlaceProvider,
  type ReplaceShopHoursRequest,
  type Shop,
  type ShopDetailResponse,
  type ShopHoursInterval,
  type ShopHoursResponse,
  type ShopListResponse,
  type ShopReview,
  type ShopReviewListResponse,
  type ShopStatus,
  type StayFormat,
  type UpdateShopRequest,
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

export const SHOP_STATUS_OPTIONS: readonly ShopStatus[] = [
  "open",
  "opening_soon",
  "temporarily_closed",
  "permanently_closed",
];

export const SHOP_STATUS_LABELS: Record<ShopStatus, string> = {
  open: "Open",
  opening_soon: "Opening soon",
  temporarily_closed: "Temporarily closed",
  permanently_closed: "Permanently closed",
};

export const PLACE_PROVIDER_LABELS: Record<PlaceProvider, string> = {
  nominatim: "OpenStreetMap (Nominatim)",
  google_places: "Google Places",
};

export const OUTLET_ACCESS_OPTIONS = ["none", "limited", "plentiful", "unknown"] as const;
export type OutletAccess = (typeof OUTLET_ACCESS_OPTIONS)[number];

export const OUTLET_ACCESS_LABELS: Record<OutletAccess, string> = {
  none: "None",
  limited: "Limited",
  plentiful: "Plentiful",
  unknown: "Unknown",
};

export const LAPTOP_POLICY_OPTIONS = [
  "welcomed",
  "zones_only",
  "weekdays_only",
  "discouraged",
  "unknown",
] as const;
export type LaptopPolicy = (typeof LAPTOP_POLICY_OPTIONS)[number];

export const LAPTOP_POLICY_LABELS: Record<LaptopPolicy, string> = {
  welcomed: "Welcomed",
  zones_only: "Designated zones only",
  weekdays_only: "Weekdays only",
  discouraged: "Discouraged",
  unknown: "Unknown",
};

export const SEATING_TYPE_OPTIONS = [
  "counter",
  "tables",
  "booths",
  "patio",
  "bar",
  "communal",
  "standing",
] as const;

export const PAYMENT_METHOD_OPTIONS = [
  "card",
  "cash",
  "apple_pay",
  "google_pay",
  "contactless",
] as const;

export const PRICE_TIER_OPTIONS = [1, 2, 3, 4] as const;

export const OFFERING_TOGGLE_OPTIONS: ReadonlyArray<{ key: string; label: string }> = [
  { key: "espresso", label: "Espresso" },
  { key: "pour_over", label: "Pour-over" },
  { key: "batch_brew", label: "Batch brew" },
  { key: "cold_brew", label: "Cold brew" },
  { key: "nitro", label: "Nitro" },
  { key: "single_origin_espresso", label: "Single-origin espresso" },
  { key: "decaf_espresso", label: "Decaf espresso" },
  { key: "decaf_filter", label: "Decaf filter" },
  { key: "tea_matcha", label: "Tea & matcha" },
  { key: "alt_milks", label: "Alternative milks" },
  { key: "pastries", label: "Pastries" },
  { key: "full_kitchen", label: "Full kitchen" },
  { key: "vegan_options", label: "Vegan options" },
  { key: "gluten_free_options", label: "Gluten-free options" },
  { key: "retail_beans", label: "Retail beans" },
];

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

export async function searchExternalPlaces(params: {
  q: string;
  provider: PlaceProvider;
  lat?: number;
  lng?: number;
}): Promise<PlaceCandidate[]> {
  const query: {
    q: string;
    provider: PlaceProvider;
    lat?: number;
    lng?: number;
  } = {
    q: params.q.trim(),
    provider: params.provider,
  };

  if (
    typeof params.lat === "number" &&
    typeof params.lng === "number" &&
    Number.isFinite(params.lat) &&
    Number.isFinite(params.lng) &&
    params.lat >= -90 &&
    params.lat <= 90 &&
    params.lng >= -180 &&
    params.lng <= 180
  ) {
    query.lat = params.lat;
    query.lng = params.lng;
  }

  const { data, error, response } = await apiClient.GET("/places/search", {
    params: { query },
  });
  if (!response.ok || !data) {
    const problem: unknown = error;
    throw toApiError(problem ?? "Failed to search places.", response.status);
  }
  return data.items ?? [];
}

export async function getExternalPlaceDetail(
  provider: PlaceProvider,
  externalId: string,
): Promise<PlaceDetail> {
  const { data, error, response } = await apiClient.GET("/places/{provider}/{externalId}", {
    params: { path: { provider, externalId } },
  });
  if (!response.ok || !data) {
    const problem: unknown = error;
    throw toApiError(problem ?? "Failed to fetch place details.", response.status);
  }
  return data;
}

export function useCreateShopMutation() {
  const qc = useQueryClient();
  return useMutation<Shop, Error, CreateShopRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/shops", {
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to create shop.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export function useUpdateShopMutation(shopId: string) {
  const qc = useQueryClient();
  return useMutation<Shop, Error, UpdateShopRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PATCH("/shops/{shopId}", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update shop.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
    },
  });
}

export function useReplaceShopHoursMutation() {
  const qc = useQueryClient();
  return useMutation<ShopHoursResponse, Error, { shopId: string; body: ReplaceShopHoursRequest }>({
    mutationFn: async ({ shopId, body }) => {
      const { data, error, response } = await apiClient.PUT("/shops/{shopId}/hours", {
        params: { path: { shopId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to save operating hours.", response.status);
      }
      return data;
    },
    onSuccess: (_data, variables) => {
      void qc.invalidateQueries({ queryKey: shopKeys.detail(variables.shopId) });
      void qc.invalidateQueries({ queryKey: shopKeys.all });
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

export function useUploadTargetPhotoMutation(
  targetType: PhotoTargetType,
  targetId: string,
  invalidateKeys: readonly (readonly unknown[])[] = [],
) {
  const qc = useQueryClient();
  return useMutation<Photo, Error, UploadShopPhotoInput>({
    mutationFn: async ({ file, category, caption, visibility }) => {
      const formData = new FormData();
      formData.append("file", file);
      formData.append("target_type", targetType);
      formData.append("target_id", targetId);
      formData.append("category", category);
      const trimmedCaption = caption?.trim();
      if (trimmedCaption) {
        formData.append("caption", trimmedCaption);
      }
      formData.append("visibility", visibility ?? "public");

      const response = await apiFetch(`${apiBaseUrl}/photos`, {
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
      for (const key of invalidateKeys) {
        void qc.invalidateQueries({ queryKey: key });
      }
    },
  });
}

export function useDeleteTargetPhotoMutation(
  invalidateKeys: readonly (readonly unknown[])[] = [],
) {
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
      for (const key of invalidateKeys) {
        void qc.invalidateQueries({ queryKey: key });
      }
    },
  });
}

export function useUploadPhotoMutation(shopId: string) {
  return useUploadTargetPhotoMutation("shop", shopId, [shopKeys.detail(shopId)]);
}

export function useDeletePhotoMutation(shopId: string) {
  return useDeleteTargetPhotoMutation([shopKeys.detail(shopId)]);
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
