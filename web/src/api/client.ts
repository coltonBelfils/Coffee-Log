import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type ApiProblem = components["schemas"]["Problem"];
export type FieldError = components["schemas"]["FieldError"];
export type User = components["schemas"]["User"];
export type AuthStatus = components["schemas"]["AuthStatusResponse"];
export type Invite = components["schemas"]["Invite"];
export type InviteCreated = components["schemas"]["InviteCreatedResponse"];
export type PasskeyCredential = components["schemas"]["PasskeyCredential"];
export type Shop = components["schemas"]["Shop"];
export type ShopStatus = Shop["status"];
export type ShopDetailResponse = components["schemas"]["ShopDetailResponse"];
export type CreateShopRequest = components["schemas"]["CreateShopRequest"];
export type UpdateShopRequest = components["schemas"]["UpdateShopRequest"];
export type ReplaceShopHoursRequest = components["schemas"]["ReplaceShopHoursRequest"];
export type ShopHoursResponse = components["schemas"]["ShopHoursResponse"];
export type ShopFacts = components["schemas"]["ShopFacts"];
export type ShopHoursInterval = components["schemas"]["ShopHoursInterval"];
export type ShopExternalRef = components["schemas"]["ShopExternalRef"];
export type ShopListResponse = components["schemas"]["ShopListResponse"];
export type ShopReview = components["schemas"]["ShopReview"];
export type ShopReviewListResponse = components["schemas"]["ShopReviewListResponse"];
export type ShopReviewSummary = components["schemas"]["ShopReviewSummary"];
export type UpsertShopReviewRequest = components["schemas"]["UpsertShopReviewRequest"];
export type StayFormat = NonNullable<components["schemas"]["StayFormat"]>;
export type PlaceProvider = components["schemas"]["PlaceProvider"];
export type PlaceCandidate = components["schemas"]["PlaceCandidate"];
export type PlaceDetail = components["schemas"]["PlaceDetail"];
export type Photo = components["schemas"]["Photo"];
export type PhotoCategory = components["schemas"]["PhotoCategory"];
export type Visibility = components["schemas"]["Visibility"];
export type BinaryCounts = components["schemas"]["BinaryCounts"];
export type CoarseCounts = components["schemas"]["CoarseCounts"];
export type BinaryRating = components["schemas"]["BinaryRating"];
export type CoarseRating = components["schemas"]["CoarseRating"];

export class ApiProblemError extends Error {
  readonly status: number;
  readonly problem: ApiProblem;

  constructor(problem: ApiProblem, fallbackStatus: number) {
    super(problem.detail ?? problem.title ?? `Request failed (${fallbackStatus})`);
    this.name = "ApiProblemError";
    this.status = problem.status || fallbackStatus;
    this.problem = problem;
  }

  fieldErrors(): Record<string, string> {
    const out: Record<string, string> = {};
    for (const item of this.problem.errors ?? []) {
      if (item.field) {
        out[item.field] = item.message;
      }
    }
    return out;
  }
}

export const apiBaseUrl =
  typeof window !== "undefined" && window.location.origin && window.location.origin !== "null"
    ? `${window.location.origin}/api/v1`
    : "/api/v1";

export const apiClient = createClient<paths>({
  baseUrl: apiBaseUrl,
  credentials: "include",
  fetch: (request) => globalThis.fetch(request),
});

export function toApiError(error: unknown, status: number): ApiProblemError {
  if (error && typeof error === "object" && "title" in error && "status" in error) {
    return new ApiProblemError(error as ApiProblem, status);
  }
  return new ApiProblemError(
    {
      type: "about:blank",
      title: "Request Failed",
      status,
      detail: typeof error === "string" ? error : "An unexpected error occurred.",
    },
    status,
  );
}
