import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type NoteTargetType,
  type UpsertUserNoteRequest,
  type UserNote,
} from "../api/client";

export const noteKeys = {
  one: (targetType: NoteTargetType, targetId: string) => ["notes", targetType, targetId] as const,
};

export async function fetchMyNote(
  targetType: NoteTargetType,
  targetId: string,
): Promise<UserNote | null> {
  const { data, error, response } = await apiClient.GET("/notes/{targetType}/{targetId}", {
    params: { path: { targetType, targetId } },
  });
  if (response.status === 404) {
    return null;
  }
  if (!response.ok || !data) {
    const problem: unknown = error;
    throw toApiError(problem ?? "Failed to load private note.", response.status);
  }
  return data;
}

export function useUpsertNoteMutation(
  targetType: NoteTargetType,
  targetId: string,
  invalidateKeys: readonly (readonly unknown[])[] = [],
) {
  const qc = useQueryClient();
  return useMutation<UserNote, Error, UpsertUserNoteRequest>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.PUT("/notes/{targetType}/{targetId}", {
        params: { path: { targetType, targetId } },
        body,
      });
      if (!response.ok || !data) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to save private note.", response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: noteKeys.one(targetType, targetId) });
      for (const key of invalidateKeys) {
        void qc.invalidateQueries({ queryKey: key });
      }
    },
  });
}

export function useDeleteNoteMutation(
  targetType: NoteTargetType,
  targetId: string,
  invalidateKeys: readonly (readonly unknown[])[] = [],
) {
  const qc = useQueryClient();
  return useMutation<void, Error, void>({
    mutationFn: async () => {
      const { error, response } = await apiClient.DELETE("/notes/{targetType}/{targetId}", {
        params: { path: { targetType, targetId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to delete private note.", response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: noteKeys.one(targetType, targetId) });
      for (const key of invalidateKeys) {
        void qc.invalidateQueries({ queryKey: key });
      }
    },
  });
}

/** True when `entity` is a saved offline copy: the service worker leaves the private note out of those. */
export function isNoteWithheld(entity: object | undefined): boolean {
  return entity !== undefined && "my_note_withheld" in entity;
}
