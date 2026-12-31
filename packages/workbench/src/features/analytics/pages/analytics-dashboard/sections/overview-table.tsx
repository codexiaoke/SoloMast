import type { AnalyticsProjectOverviewRow } from '@solomast/api-client';
import { useState } from 'react';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { ANA_INPUT_CLS } from '../../../api/use-analytics';

/** Tabular cross-project analytics overview distinguishing connected vs unconnected projects. */
export function AnalyticsOverviewTable({
  rows,
  onInspect,
  onConfigure,
}: {
  rows: AnalyticsProjectOverviewRow[];
  onInspect: (projectId: string) => void;
  onConfigure: (projectId: string) => void;
}) {
  const [query, setQuery] = useState('');
  const [onlyConnected, setOnlyConnected] = useState(false);

  const filtered = rows.filter((r) => {
    if (onlyConnected && !r.connected) return false;
    if (!query.trim()) return true;
    const q = query.trim().toLowerCase();
    return r.projectName.toLowerCase().includes(q) || r.projectSlug.toLowerCase().includes(q);
  });

  if (rows.length === 0) {
    return (
      <EmptyState
        title="当前空间尚未创建项目"
        description="创建项目后即可在此为其开启无 Cookie 埋点采集与版本健康看板。"
      />
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <input
          type="search"
          autoComplete="off"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="搜索项目名称或标识…"
          className={`${ANA_INPUT_CLS} max-w-xs`}
        />
        <Button
          size="sm"
          variant={onlyConnected ? 'secondary' : 'ghost'}
          onClick={() => setOnlyConnected((v) => !v)}
        >
          {onlyConnected ? '仅看已接入' : '显示全部项目'}
        </Button>
      </div>

      <div className="overflow-x-auto border-y border-[var(--sm-hairline)]">
        <table className="w-full min-w-[720px] border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--sm-hairline)] text-[11.5px] font-medium text-[var(--sm-text-muted)]">
              <th className="py-2 pr-3 font-medium">项目</th>
              <th className="px-3 py-2 font-medium">采集状态</th>
              <th className="px-3 py-2 font-medium text-right">DAU / WAU</th>
              <th className="px-3 py-2 font-medium text-right">周期事件</th>
              <th className="px-3 py-2 font-medium">最新活跃版本</th>
              <th className="px-3 py-2 font-medium text-right">未处理异常 / 反馈</th>
              <th className="py-2 pl-3 font-medium text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--sm-hairline)]">
            {filtered.map((row) => (
              <tr key={row.projectId} className="hover:bg-[var(--sm-bg-hover)]">
                <td className="py-2.5 pr-3">
                  <div className="font-medium text-[var(--sm-text)]">{row.projectName}</div>
                  <div className="font-mono text-[11.5px] text-[var(--sm-text-muted)]">
                    {row.projectSlug}
                  </div>
                </td>
                <td className="px-3 py-2.5">
                  {!row.connected ? (
                    <Badge tone="neutral">未接入埋点</Badge>
                  ) : row.enabled ? (
                    <Badge tone="ok">采集中 · 今日 {row.eventsToday}</Badge>
                  ) : (
                    <Badge tone="warn">已暂停</Badge>
                  )}
                </td>
                <td className="px-3 py-2.5 text-right font-mono text-[12.5px] text-[var(--sm-text)]">
                  {row.connected ? `${row.dau} / ${row.wau}` : '—'}
                </td>
                <td className="px-3 py-2.5 text-right font-mono text-[12.5px] text-[var(--sm-text)]">
                  {row.connected ? row.eventsInPeriod.toLocaleString() : '—'}
                </td>
                <td className="px-3 py-2.5 font-mono text-[12px] text-[var(--sm-text-muted)]">
                  {row.latestVersion || '—'}
                </td>
                <td className="px-3 py-2.5 text-right font-mono text-[12.5px]">
                  <span
                    className={
                      row.openErrors > 0
                        ? 'text-[var(--sm-danger-text)]'
                        : 'text-[var(--sm-text-muted)]'
                    }
                  >
                    {row.openErrors} 异常
                  </span>
                  <span className="mx-1 text-[var(--sm-text-muted)]">/</span>
                  <span className="text-[var(--sm-text-muted)]">{row.openFeedback} 反馈</span>
                </td>
                <td className="py-2.5 pl-3 text-right">
                  <div className="inline-flex items-center gap-1.5">
                    {row.connected ? (
                      <Button size="sm" variant="ghost" onClick={() => onInspect(row.projectId)}>
                        版本与趋势
                      </Button>
                    ) : null}
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => onConfigure(row.projectId)}
                    >
                      {row.connected ? '接入配置' : '开启采集'}
                    </Button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
