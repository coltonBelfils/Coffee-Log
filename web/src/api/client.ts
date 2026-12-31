import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type ApiProblem = components["schemas"]["Problem"];
export type FieldError = components["schemas"]["FieldError"];
export type User = components["schemas"]["User"];
export type AuthStatus = components["schemas"]["AuthStatusResponse"];
export type Invite = components["schemas"]["Invite"];
export type CreateInviteRequest = components["schemas"]["CreateInviteRequest"];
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
export type ObservationSummary = components["schemas"]["ObservationSummary"];
export type ObservationsByTimeOfDay = components["schemas"]["ObservationsByTimeOfDay"];
export type EntityRevision = components["schemas"]["EntityRevision"];
export type EntityRevisionListResponse = components["schemas"]["EntityRevisionListResponse"];
export type StayFormat = NonNullable<components["schemas"]["StayFormat"]>;
export type PlaceProvider = components["schemas"]["PlaceProvider"];
export type PlaceCandidate = components["schemas"]["PlaceCandidate"];
export type PlaceDetail = components["schemas"]["PlaceDetail"];
export type Photo = components["schemas"]["Photo"];
export type PhotoCategory = components["schemas"]["PhotoCategory"];
export type PhotoTargetType = components["schemas"]["PhotoTargetType"];
export type Visibility = components["schemas"]["Visibility"];
export type BinaryCounts = components["schemas"]["BinaryCounts"];
export type CoarseCounts = components["schemas"]["CoarseCounts"];
export type BinaryRating = components["schemas"]["BinaryRating"];
export type CoarseRating = components["schemas"]["CoarseRating"];
export type Roaster = components["schemas"]["Roaster"];
export type RoasterDetailResponse = components["schemas"]["RoasterDetailResponse"];
export type RoasterListResponse = components["schemas"]["RoasterListResponse"];
export type CreateRoasterRequest = components["schemas"]["CreateRoasterRequest"];
export type UpdateRoasterRequest = components["schemas"]["UpdateRoasterRequest"];
export type RoastLevel = components["schemas"]["RoastLevel"];
export type RoastStyle = components["schemas"]["RoastStyle"];
export type ProcessingMethod = components["schemas"]["ProcessingMethod"];
export type BeanStatus = components["schemas"]["BeanStatus"];
export type BeanOrigin = components["schemas"]["BeanOrigin"];
export type Bean = components["schemas"]["Bean"];
export type BeanDetailResponse = components["schemas"]["BeanDetailResponse"];
export type BeanListResponse = components["schemas"]["BeanListResponse"];
export type CreateBeanRequest = components["schemas"]["CreateBeanRequest"];
export type UpdateBeanRequest = components["schemas"]["UpdateBeanRequest"];
export type BeanReview = components["schemas"]["BeanReview"];
export type BeanReviewListResponse = components["schemas"]["BeanReviewListResponse"];
export type BeanReviewSummary = components["schemas"]["BeanReviewSummary"];
export type UpsertBeanReviewRequest = components["schemas"]["UpsertBeanReviewRequest"];
export type ShopBean = components["schemas"]["ShopBean"];
export type ShopBeanListResponse = components["schemas"]["ShopBeanListResponse"];
export type UpsertShopBeanRequest = components["schemas"]["UpsertShopBeanRequest"];
export type UpdateShopBeanRequest = components["schemas"]["UpdateShopBeanRequest"];
export type MenuItem = components["schemas"]["MenuItem"];
export type MenuItemListResponse = components["schemas"]["MenuItemListResponse"];
export type MenuItemDetailResponse = components["schemas"]["MenuItemDetailResponse"];
export type CreateMenuItemRequest = components["schemas"]["CreateMenuItemRequest"];
export type UpdateMenuItemRequest = components["schemas"]["UpdateMenuItemRequest"];
export type MenuItemReview = components["schemas"]["MenuItemReview"];
export type MenuItemReviewListResponse = components["schemas"]["MenuItemReviewListResponse"];
export type MenuItemReviewSummary = components["schemas"]["MenuItemReviewSummary"];
export type UpsertMenuItemReviewRequest = components["schemas"]["UpsertMenuItemReviewRequest"];
export type Visit = components["schemas"]["Visit"];
export type VisitListResponse = components["schemas"]["VisitListResponse"];
export type CreateVisitRequest = components["schemas"]["CreateVisitRequest"];
export type UpdateVisitRequest = components["schemas"]["UpdateVisitRequest"];
export type UserNote = components["schemas"]["UserNote"];
export type NoteTargetType = components["schemas"]["NoteTargetType"];
export type UpsertUserNoteRequest = components["schemas"]["UpsertUserNoteRequest"];
export type UserList = components["schemas"]["List"];
export type UserListItem = components["schemas"]["ListItem"];
export type UserListDetailResponse = components["schemas"]["ListDetailResponse"];
export type ListTargetType = components["schemas"]["ListTargetType"];
export type CreateListRequest = components["schemas"]["CreateListRequest"];
export type UpdateListRequest = components["schemas"]["UpdateListRequest"];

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
