import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type CreateListRequest,
  type ListTargetType,
  type UpdateListRequest,
  type UserList,
  type UserListDetailResponse,
} from "../api/client";

export const listKeys = {
  all: ["lists"] as const,
  collection: ["lists", "collection"] as const,
  forTarget: (targetType: ListTargetType, targetId: string) =>
    ["lists", "target", targetType, targetId] as const,
  detail: (listId: string) => ["lists", "detail", listId] as const,
};

const membershipKey = ["lists", "membership"] as const;

async function fetchLists(target?: { target_type: ListTargetType; target_id: string }) {
  const { data, error, response } = await apiClient.GET("/lists", { params: { query: target } });
  if (!response.ok || !data) {
    const problem: unknown = error;
    throw toApiError(problem ?? "Failed to load lists.", response.status);
  }
  return data.items;
}

export function useListsQuery() {
  return useQuery<UserList[], Error>({
    queryKey: listKeys.collection,
    queryFn: () => fetchLists(),
  });
}

/** Lists with `contains_target` filled in for one shop, roaster, bean or menu item. */
export function useListsForTargetQuery(
  targetType: ListTargetType,
  targetId: string,
  enabled: boolean,
) {
  return useQuery<UserList[], Error>({
    queryKey: listKeys.forTarget(targetType, targetId),
    queryFn: () => fetchLists({ target_type: targetType, target_id: targetId }),
    enabled,
  });
}

export function useListDetailQuery(listId: string | undefined) {
  return useQuery<UserListDetailResponse, Error>({
    queryKey: listKeys.detail(listId ?? ""),
    enabled: Boolean(listId),
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/lists/{listId}", {
        params: { path: { listId: listId ?? "" } },
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to load list.", response.status);
      }
      return data;
    },
  });
}

export function useCreateListMutation() {
  const qc = useQueryClient();
  return useMutation<UserList, Error, CreateListRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/lists", { body });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to create list.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: listKeys.all });
    },
  });
}

export function useUpdateListMutation(listId: string) {
  const qc = useQueryClient();
  return useMutation<UserList, Error, UpdateListRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PATCH("/lists/{listId}", {
        params: { path: { listId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update list.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: listKeys.all });
    },
  });
}

export function useDeleteListMutation(listId: string) {
  const qc = useQueryClient();
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      const { error, response } = await apiClient.DELETE("/lists/{listId}", {
        params: { path: { listId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete list.", response.status);
      }
    },
    onSuccess: () => {
      // The deleted list's own page is still mounted here: mark it stale without refetching a 404.
      void qc.invalidateQueries({ queryKey: listKeys.detail(listId), refetchType: "none" });
      void qc.invalidateQueries({ queryKey: listKeys.collection });
      void qc.invalidateQueries({ queryKey: [...listKeys.all, "target"] });
    },
  });
}

export interface ListMembershipChange {
  listId: string;
  targetType: ListTargetType;
  targetId: string;
  saved: boolean;
}

/** Saves a target to a list or takes it out, updating open views before the server answers. */
export function useListMembershipMutation() {
  const qc = useQueryClient();

  function markSaved({ listId, targetType, targetId }: ListMembershipChange, saved: boolean) {
    qc.setQueryData<UserList[]>(listKeys.forTarget(targetType, targetId), (lists) =>
      lists?.map((list) => (list.id === listId ? { ...list, contains_target: saved } : list)),
    );
  }

  return useMutation<void, Error, ListMembershipChange>({
    mutationKey: membershipKey,
    mutationFn: async ({ listId, targetType, targetId, saved }) => {
      const init = { params: { path: { listId, targetType, targetId } } };
      const path = "/lists/{listId}/items/{targetType}/{targetId}" as const;
      const { error, response } = saved
        ? await apiClient.PUT(path, init)
        : await apiClient.DELETE(path, init);
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to update list.", response.status);
      }
    },
    onMutate: async (change) => {
      await qc.cancelQueries({ queryKey: listKeys.forTarget(change.targetType, change.targetId) });
      markSaved(change, change.saved);
    },
    onError: (_err, change) => markSaved(change, !change.saved),
    onSettled: () => {
      // While another toggle is still in flight, a refetch would briefly undo it on screen.
      if (qc.isMutating({ mutationKey: membershipKey }) === 1) {
        void qc.invalidateQueries({ queryKey: listKeys.all });
      }
    },
  });
}
