import type { AuthSession } from '@solomast/api-client';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';

export interface SessionListSectionProps {
  sessions: readonly AuthSession[];
  loading: boolean;
  revokingId: string | null;
  onRevoke: (sessionId: string) => void;
}

/** Active login session inventory allowing the user to kick out other browsers/devices. */
export function SessionListSection({
  sessions,
  loading,
  revokingId,
  onRevoke,
}: SessionListSectionProps) {
  if (loading) return <ListRowsSkeleton rows={3} />;

  if (sessions.length === 0) {
    return (
      <div className="rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] px-6 py-10 text-center text-[12.5px] text-[var(--sm-text-muted)]">
        当前没有在线登录会话。
      </div>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)]">
      {sessions.map((sess) => (
        <div
          key={sess.id}
          className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                {sess.userAgent || '未知客户端'}
              </span>
              {sess.current ? <Badge tone="ok">当前会话</Badge> : null}
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11.5px] text-[var(--sm-text-muted)]">
              <span className="sm-mono">IP：{sess.ipAddr || '本地'}</span>
              <span>最近活跃：{new Date(sess.lastSeenAt).toLocaleString('zh-CN')}</span>
              <span>过期时间：{new Date(sess.expiresAt).toLocaleDateString('zh-CN')}</span>
            </div>
          </div>

          {!sess.current ? (
            <Button
              variant="danger-outline"
              size="sm"
              disabled={revokingId === sess.id}
              onClick={() => onRevoke(sess.id)}
            >
              {revokingId === sess.id ? '下线中…' : '强制下线'}
            </Button>
          ) : null}
        </div>
      ))}
    </div>
  );
}
