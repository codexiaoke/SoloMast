import type { AuditResult } from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { cn } from '../../../../shared/lib/cn';
import {
  useChangeAccountPassword,
  useConfirmSecurityTotp,
  useDisableSecurityTotp,
  useRevokeSecuritySession,
  useSecurityAuditLogs,
  useSecurityProfile,
  useSecuritySessions,
  useSetupSecurityTotp,
} from './api/use-security';
import { AccountProtectionSection } from './sections/account-protection';
import { AuditLogPanel } from './sections/audit-log-panel';
import { SessionListSection } from './sections/session-list';

type SecurityTab = 'protection' | 'sessions' | 'audit';

/** Account security, TOTP two-factor, session management, and redacted audit log center. */
export function AccountSecurityPage() {
  const { workspace } = useWorkspace();
  const [tab, setTab] = useState<SecurityTab>('protection');
  const [actionPrefix, setActionPrefix] = useState('');
  const [resultFilter, setResultFilter] = useState('');
  const [query, setQuery] = useState('');

  const profileQuery = useSecurityProfile(workspace.id);
  const sessionsQuery = useSecuritySessions(workspace.id);
  const auditsQuery = useSecurityAuditLogs(workspace.id, {
    actionPrefix: actionPrefix || undefined,
    result: (resultFilter || undefined) as AuditResult | undefined,
    q: query,
  });

  const setupTotp = useSetupSecurityTotp();
  const confirmTotp = useConfirmSecurityTotp(workspace.id);
  const disableTotp = useDisableSecurityTotp(workspace.id);
  const changePassword = useChangeAccountPassword(workspace.id);
  const revokeSession = useRevokeSecuritySession(workspace.id);

  const sessions = sessionsQuery.data?.items ?? [];
  const audits = auditsQuery.data?.items ?? [];
  const profile = profileQuery.data;

  return (
    <PageShell
      title="账户与安全"
      description="管理登录密码、TOTP 两步验证、在线设备会话，并检索脱敏后的全量安全审计日志。"
      actions={
        profile ? (
          <div className="flex items-center gap-2">
            <Badge tone="neutral">{profile.user.username}</Badge>
            <Badge tone={profile.totpEnabled ? 'ok' : 'warn'}>
              {profile.totpEnabled ? '2FA 已保护' : '未开 2FA'}
            </Badge>
          </div>
        ) : null
      }
    >
      <div className="inline-flex w-fit rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
        {(
          [
            ['protection', '登录与两步验证'],
            ['sessions', `在线会话 (${sessions.length})`],
            ['audit', `安全审计日志 (${auditsQuery.data?.total ?? 0})`],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            onClick={() => setTab(id)}
            className={cn(
              'cursor-pointer rounded-[var(--sm-radius-sm)] px-3 py-1.5 text-[12.5px] font-medium transition-colors',
              tab === id
                ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
            )}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === 'protection' ? (
        <AccountProtectionSection
          profile={profile}
          settingUpTotp={setupTotp.isPending}
          confirmingTotp={confirmTotp.isPending}
          disablingTotp={disableTotp.isPending}
          changingPassword={changePassword.isPending}
          onSetupTotp={() => setupTotp.mutateAsync()}
          onConfirmTotp={async (code) => {
            const res = await confirmTotp.mutateAsync(code);
            return res.recoveryCodes;
          }}
          onDisableTotp={async (password, code) => {
            await disableTotp.mutateAsync({ password, ...(code ? { code } : {}) });
          }}
          onChangePassword={async (currentPassword, newPassword, revokeOtherSessions) => {
            await changePassword.mutateAsync({
              currentPassword,
              newPassword,
              revokeOtherSessions,
            });
          }}
        />
      ) : null}

      {tab === 'sessions' ? (
        <SessionListSection
          sessions={sessions}
          loading={sessionsQuery.isLoading}
          revokingId={revokeSession.isPending ? (revokeSession.variables ?? null) : null}
          onRevoke={(id) => revokeSession.mutate(id)}
        />
      ) : null}

      {tab === 'audit' ? (
        <AuditLogPanel
          items={audits}
          loading={auditsQuery.isLoading}
          actionPrefix={actionPrefix}
          result={resultFilter}
          query={query}
          onActionPrefixChange={setActionPrefix}
          onResultChange={setResultFilter}
          onQueryChange={setQuery}
        />
      ) : null}
    </PageShell>
  );
}
