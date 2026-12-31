import { useInfiniteQuery } from "@tanstack/react-query";
import { apiClient, toApiError, type EntityRevision, type EntityRevisionListResponse } from "../api/client";

export type RevisionEntityType = EntityRevision["entity_type"];

const PAGE_SIZE = 10;

function requestRevisions(entityType: RevisionEntityType, id: string, cursor: string | undefined) {
  const query = { limit: PAGE_SIZE, cursor };
  switch (entityType) {
    case "shop":
      return apiClient.GET("/shops/{shopId}/revisions", { params: { path: { shopId: id }, query } });
    case "roaster":
      return apiClient.GET("/roasters/{roasterId}/revisions", {
        params: { path: { roasterId: id }, query },
      });
    case "bean":
      return apiClient.GET("/beans/{beanId}/revisions", { params: { path: { beanId: id }, query } });
    case "menu_item":
      return apiClient.GET("/menu-items/{itemId}/revisions", {
        params: { path: { itemId: id }, query },
      });
  }
}

/** Keyed by the entry's current version, so any edit starts a fresh history by itself. */
export function useRevisionsQuery(
  entityType: RevisionEntityType,
  entityId: string,
  currentVersion: number,
) {
  return useInfiniteQuery<EntityRevisionListResponse, Error>({
    queryKey: ["revisions", entityType, entityId, currentVersion],
    initialPageParam: undefined,
    getNextPageParam: (last) => last.page.next_cursor ?? undefined,
    queryFn: async ({ pageParam }) => {
      const { data, error, response } = await requestRevisions(
        entityType,
        entityId,
        pageParam as string | undefined,
      );
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load edit history.", response.status);
      }
      return data;
    },
  });
}
