import type { AuditLogEntry, AuditResult } from '@solomast/api-client';

import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';

const ACTION_FILTER_OPTIONS = [
  { id: '', label: '全部模块' },
  { id: 'auth.', label: '认证与会话' },
  { id: 'git.', label: '代码仓库' },
  { id: 'errtrack.', label: '应用异常' },
  { id: 'notify.', label: '通知渠道' },
  { id: 'feedback.', label: '用户反馈' },
  { id: 'secret.', label: '密钥管理' },
];

const RESULT_FILTER_OPTIONS = [
  { id: '', label: '全部结果' },
  { id: 'success', label: '成功' },
  { id: 'failed', label: '失败' },
  { id: 'denied', label: '已拒绝' },
];

const RESULT_META: Record<AuditResult, { label: string; tone: SemanticTone }> = {
  success: { label: '成功', tone: 'ok' },
  failed: { label: '失败', tone: 'error' },
  denied: { label: '拒绝', tone: 'warn' },
};

export interface AuditLogPanelProps {
  items: readonly AuditLogEntry[];
  loading: boolean;
  actionPrefix: string;
  result: string;
  query: string;
  onActionPrefixChange: (v: string) => void;
  onResultChange: (v: string) => void;
  onQueryChange: (v: string) => void;
}

/** Redacted security audit log viewer with module, outcome, and keyword filters. */
export function AuditLogPanel({
  items,
  loading,
  actionPrefix,
  result,
  query,
  onActionPrefixChange,
  onResultChange,
  onQueryChange,
}: AuditLogPanelProps) {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-[180px] flex-1 sm:max-w-[280px]">
          <input
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder="搜索动作、目标 ID、操作人或 IP…"
            aria-label="搜索安全审计日志"
            className="h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)] focus:outline-none"
          />
        </div>
        <PopoverSelect
          ariaLabel="按模块筛选审计日志"
          prefixLabel="模块"
          compact
          value={actionPrefix}
          options={ACTION_FILTER_OPTIONS}
          onChange={onActionPrefixChange}
        />
        <PopoverSelect
          ariaLabel="按结果筛选审计日志"
          prefixLabel="结果"
          compact
          value={result}
          options={RESULT_FILTER_OPTIONS}
          onChange={onResultChange}
        />
      </div>

      {loading ? (
        <ListRowsSkeleton rows={5} />
      ) : items.length === 0 ? (
        <div className="rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] px-6 py-10 text-center text-[12.5px] text-[var(--sm-text-muted)]">
          当前筛选条件下没有安全审计记录。
        </div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)]">
          {items.map((item) => {
            const meta = RESULT_META[item.result];
            const detailEntries = Object.entries(item.details ?? {});
            return (
              <div key={item.id} className="space-y-1.5 px-4 py-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={meta.tone}>{meta.label}</Badge>
                    <code className="sm-mono text-[12.5px] font-semibold text-[var(--sm-text)]">
                      {item.action}
                    </code>
                    <span className="text-[12px] text-[var(--sm-text-muted)]">
                      {item.targetType} / <span className="sm-mono">{item.targetId}</span>
                    </span>
                  </div>
                  <span className="shrink-0 text-[11.5px] text-[var(--sm-text-muted)]">
                    {new Date(item.createdAt).toLocaleString('zh-CN')}
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span>
                    操作者：
                    {item.actorDisplayName || item.actorUsername || item.actorId || '匿名/系统'}
                  </span>
                  {item.ipAddr ? <span className="sm-mono">IP：{item.ipAddr}</span> : null}
                  {detailEntries.length > 0 ? (
                    <span className="sm-mono truncate">
                      {detailEntries
                        .slice(0, 4)
                        .map(([k, v]) => `${k}=${typeof v === 'string' ? v : JSON.stringify(v)}`)
                        .join(' · ')}
                    </span>
                  ) : null}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
