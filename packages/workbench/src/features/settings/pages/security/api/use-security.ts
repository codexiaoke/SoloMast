import {
  type AuditResult,
  type ChangePasswordRequest,
  changePassword,
  confirmTotp,
  disableTotp,
  getAuthMe,
  listAuditLogs,
  listAuthSessions,
  revokeAuthSession,
  setupTotp,
  type TotpDisableRequest,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../../../core/api-context';
import { useToastStore } from '../../../../../shared/hooks/use-toast';

export const securityKeys = {
  all: (workspaceId: string) => [workspaceId, 'security'] as const,
  me: (workspaceId: string) => [workspaceId, 'security', 'me'] as const,
  sessions: (workspaceId: string) => [workspaceId, 'security', 'sessions'] as const,
  audits: (
    workspaceId: string,
    filter: { actionPrefix?: string; result?: string; q?: string; limit?: number; offset?: number },
  ) => [workspaceId, 'security', 'audits', filter] as const,
};

/** Loads current authenticated user profile and TOTP enrollment status. */
export function useSecurityProfile(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: securityKeys.me(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => getAuthMe({ client, signal }),
  });
}

/** Lists active browser and API login sessions for the signed-in user. */
export function useSecuritySessions(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: securityKeys.sessions(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => listAuthSessions({ client, signal }),
  });
}

/** Revokes one active session belonging to the signed-in user. */
export function useRevokeSecuritySession(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (sessionId: string) => revokeAuthSession({ client, path: { sessionId } }),
    onSuccess: () => {
      toast('已强制下线该登录会话');
      void queryClient.invalidateQueries({ queryKey: securityKeys.all(workspaceId) });
    },
  });
}

/** Initiates pending TOTP secret generation. */
export function useSetupSecurityTotp() {
  const client = useApiClient();
  return useMutation({
    mutationFn: () => setupTotp({ client }),
  });
}

/** Confirms TOTP enrollment with a 6-digit code and returns one-time recovery codes. */
export function useConfirmSecurityTotp(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (code: string) => confirmTotp({ client, body: { code } }),
    onSuccess: () => {
      toast('已开启 TOTP 两步验证，请妥善保存恢复码');
      void queryClient.invalidateQueries({ queryKey: securityKeys.all(workspaceId) });
    },
  });
}

/** Disables TOTP authentication after re-verifying password and optional code. */
export function useDisableSecurityTotp(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (body: TotpDisableRequest) => disableTotp({ client, body }),
    onSuccess: () => {
      toast('已关闭 TOTP 两步验证');
      void queryClient.invalidateQueries({ queryKey: securityKeys.all(workspaceId) });
    },
  });
}

/** Changes the signed-in user's password and optionally revokes other active sessions. */
export function useChangeAccountPassword(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (body: ChangePasswordRequest) => changePassword({ client, body }),
    onSuccess: (res) => {
      toast(
        res.revokedOtherSessions > 0
          ? `密码已更新，已下线 ${res.revokedOtherSessions} 个其他会话`
          : '登录密码已更新',
      );
      void queryClient.invalidateQueries({ queryKey: securityKeys.all(workspaceId) });
    },
  });
}

/** Lists redacted security audit log entries scoped to the active workspace. */
export function useSecurityAuditLogs(
  workspaceId: string,
  filter: { actionPrefix?: string; result?: AuditResult; q?: string; limit?: number },
) {
  const client = useApiClient();
  const normalized = {
    actionPrefix: filter.actionPrefix || undefined,
    result: filter.result || undefined,
    q: filter.q?.trim() || undefined,
    limit: filter.limit ?? 50,
  };
  return useQuery({
    queryKey: securityKeys.audits(workspaceId, normalized),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listAuditLogs({
        client,
        path: { workspaceId },
        query: normalized,
        signal,
      }),
  });
}
