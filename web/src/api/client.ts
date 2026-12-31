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
export type ShopFacts = components["schemas"]["ShopFacts"];
export type ShopListResponse = components["schemas"]["ShopListResponse"];
export type ShopReviewSummary = components["schemas"]["ShopReviewSummary"];
export type StayFormat = NonNullable<components["schemas"]["StayFormat"]>;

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

const baseUrl =
  typeof window !== "undefined" && window.location.origin && window.location.origin !== "null"
    ? `${window.location.origin}/api/v1`
    : "/api/v1";

export const apiClient = createClient<paths>({
  baseUrl,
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
