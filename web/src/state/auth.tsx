import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  apiClient,
  toApiError,
  type AuthStatus,
  type Invite,
  type InviteCreated,
  type PasskeyCredential,
  type User,
} from "../api/client";
import { createPasskey, getPasskey } from "../api/webauthn";
import { DEFAULT_APP_NAME } from "../config/brand";

export const authKeys = {
  health: ["health"] as const,
  status: ["auth", "status"] as const,
  me: ["auth", "me"] as const,
  invites: ["auth", "invites"] as const,
  passkeys: ["auth", "passkeys"] as const,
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
      qc.removeQueries({ queryKey: authKeys.passkeys });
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

export function useRevokeInviteMutation() {
  const qc = useQueryClient();
  return useMutation<void, Error, string>({
    mutationFn: async (inviteId) => {
      const { error, response } = await apiClient.DELETE("/auth/invites/{inviteId}", {
        params: { path: { inviteId } },
      });
      if (!response.ok || error) {
        const problem: unknown = error;
        throw toApiError(problem ?? "Failed to revoke invite.", response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: authKeys.invites });
    },
  });
}

export function usePasskeysQuery(enabled: boolean) {
  return useQuery<PasskeyCredential[]>({
    queryKey: authKeys.passkeys,
    enabled,
    queryFn: async () => {
      const { data, error, response } = await apiClient.GET("/auth/passkeys");
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data.items;
    },
  });
}

export function useRegisterPasskeyMutation() {
  const qc = useQueryClient();
  return useMutation<PasskeyCredential, Error, { nickname?: string }>({
    mutationFn: async ({ nickname }) => {
      const begin = await apiClient.POST("/auth/passkeys/register/begin");
      if (begin.error || !begin.data) {
        throw toApiError(begin.error, begin.response.status);
      }
      const credential = await createPasskey(begin.data.options);
      const trimmedNickname = nickname?.trim();
      const finish = await apiClient.POST("/auth/passkeys/register/finish", {
        body: {
          challenge_id: begin.data.challenge_id,
          nickname: trimmedNickname || undefined,
          credential,
        },
      });
      if (finish.error || !finish.data) {
        throw toApiError(finish.error, finish.response.status);
      }
      return finish.data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: authKeys.passkeys });
    },
  });
}

export function usePasskeyLoginMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ email }: { email?: string }) => {
      const trimmedEmail = email?.trim();
      const begin = await apiClient.POST("/auth/passkeys/login/begin", {
        body: trimmedEmail ? { email: trimmedEmail } : {},
      });
      if (!begin.response.ok || !begin.data) {
        throw toApiError("Unable to start passkey sign-in.", begin.response.status);
      }
      const credential = await getPasskey(begin.data.options);
      const finish = await apiClient.POST("/auth/passkeys/login/finish", {
        body: {
          challenge_id: begin.data.challenge_id,
          credential,
        },
      });
      if (finish.error || !finish.data) {
        throw toApiError(finish.error, finish.response.status);
      }
      return finish.data;
    },
    onSuccess: (data) => {
      qc.setQueryData(authKeys.me, data.user);
    },
  });
}

export function useRenamePasskeyMutation() {
  const qc = useQueryClient();
  return useMutation<PasskeyCredential, Error, { credentialId: string; nickname: string }>({
    mutationFn: async ({ credentialId, nickname }) => {
      const { data, error, response } = await apiClient.PATCH("/auth/passkeys/{credentialId}", {
        params: { path: { credentialId } },
        body: { nickname: nickname.trim() },
      });
      if (error || !data) {
        throw toApiError(error, response.status);
      }
      return data;
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: authKeys.passkeys });
    },
  });
}

export function useDeletePasskeyMutation() {
  const qc = useQueryClient();
  return useMutation<void, Error, { credentialId: string }>({
    mutationFn: async ({ credentialId }) => {
      const { error, response } = await apiClient.DELETE("/auth/passkeys/{credentialId}", {
        params: { path: { credentialId } },
      });
      if (!response.ok || error) {
        throw toApiError(error, response.status);
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: authKeys.passkeys });
    },
  });
}
