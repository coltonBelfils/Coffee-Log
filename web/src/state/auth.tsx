import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient, toApiError, type AuthStatus, type Invite, type InviteCreated, type User } from "../api/client";
import { DEFAULT_APP_NAME } from "../config/brand";

export const authKeys = {
  health: ["health"] as const,
  status: ["auth", "status"] as const,
  me: ["auth", "me"] as const,
  invites: ["auth", "invites"] as const,
};

export function useAppName(): string {
  const query = useQuery({
    queryKey: authKeys.health,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/health");
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    staleTime: 5 * 60 * 1000,
    retry: false,
  });
  return query.data?.app_name ?? DEFAULT_APP_NAME;
}

export function useAuthStatus() {
  return useQuery<AuthStatus>({
    queryKey: authKeys.status,
    queryFn: async () => {
      const { data, response } = await apiClient.GET("/auth/status");
      if (!response.ok || !data) {
        throw toApiError("Failed to load authentication status.", response.status);
      }
      return data;
    },
  });
}

export function useCurrentUser(enabled: boolean) {
  return useQuery<User | null>({
    queryKey: authKeys.me,
    enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/auth/me");
      if (response.status === 401) {
        return null;
      }
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    retry: false,
  });
}

export function useBootstrapMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { email: string; display_name: string; password: string }) => {
      const { data, error, response } = await apiClient.POST("/auth/bootstrap", { body });
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    onSuccess: (data) => {
      qc.setQueryData(authKeys.me, data.user);
      void qc.invalidateQueries({ queryKey: authKeys.status });
    },
  });
}

export function useLoginMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { email: string; password: string }) => {
      const { data, error, response } = await apiClient.POST("/auth/login", { body });
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    onSuccess: (data) => {
      qc.setQueryData(authKeys.me, data.user);
    },
  });
}

export function useRegisterMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { invite_code: string; email: string; display_name: string; password: string }) => {
      const { data, error, response } = await apiClient.POST("/auth/register", { body });
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    onSuccess: (data) => {
      qc.setQueryData(authKeys.me, data.user);
      void qc.invalidateQueries({ queryKey: authKeys.status });
    },
  });
}

export function useLogoutMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { response } = await apiClient.POST("/auth/logout");
      if (!response.ok) {
        throw toApiError("Failed to sign out.", response.status);
      }
    },
    onSuccess: () => {
      qc.setQueryData(authKeys.me, null);
      qc.removeQueries({ queryKey: authKeys.invites });
    },
  });
}

export function useInvitesQuery(enabled: boolean) {
  return useQuery<Invite[]>({
    queryKey: authKeys.invites,
    enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/auth/invites");
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data.items;
    },
  });
}

export function useCreateInviteMutation() {
  const qc = useQueryClient();
  return useMutation<InviteCreated, Error, { label?: string | null; max_uses: number; expires_in_hours: number }>({
    mutationFn: async (body) => {
      const { data, error, response } = await apiClient.POST("/auth/invites", { body });
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: authKeys.invites });
    },
  });
}
