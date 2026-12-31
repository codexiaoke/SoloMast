import type { AnalyticsBreakdownItem, AnalyticsProjectSummaryResponse } from '@solomast/api-client';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';

function BreakdownList({ title, items }: { title: string; items: AnalyticsBreakdownItem[] }) {
  const maxEvents = Math.max(1, ...items.map((i) => i.events));
  return (
    <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3">
      <div className="text-[12.5px] font-semibold text-[var(--sm-text)]">{title}</div>
      {items.length === 0 ? (
        <div className="text-[12px] text-[var(--sm-text-muted)]">周期内暂无上报记录</div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {items.map((it) => (
            <div
              key={it.key}
              className="flex items-center justify-between gap-3 py-1.5 text-[12.5px]"
            >
              <span className="truncate font-mono text-[var(--sm-text)]">{it.key}</span>
              <div className="flex shrink-0 items-center gap-2.5">
                <div className="h-1.5 w-20 overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                  <div
                    className="h-full rounded-full bg-[var(--sm-accent-text)]"
                    style={{ width: `${Math.max(4, Math.round((it.events / maxEvents) * 100))}%` }}
                  />
                </div>
                <span className="w-16 text-right font-mono text-[12px] text-[var(--sm-text-muted)]">
                  {it.events} 次
                </span>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

/** Single-project daily active trend, version adoption matrix, and platform/event breakdown. */
export function ProjectDetailPanel({
  summary,
  onConfigure,
}: {
  summary: AnalyticsProjectSummaryResponse | undefined;
  onConfigure: () => void;
}) {
  if (!summary) {
    return (
      <div className="py-8 text-center text-[13px] text-[var(--sm-text-muted)]">
        正在加载项目数据…
      </div>
    );
  }
  if (!summary.connected && summary.totalEvents === 0) {
    return (
      <EmptyState
        title={`「${summary.projectName}」尚未接入埋点`}
        description="开启采集后会生成专属 Telemetry Key，支持 Web、桌面客户端与 CLI 的无 Cookie 轻量事件上报。"
        action={
          <Button variant="secondary" onClick={onConfigure}>
            立即配置接入
          </Button>
        }
      />
    );
  }

  const maxDaily = Math.max(1, ...summary.daily.map((d) => d.events));

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
        <span className="font-semibold text-[var(--sm-text)]">{summary.projectName}</span>
        <Badge tone="accent">DAU {summary.dau}</Badge>
        <Badge tone="neutral">WAU {summary.wau}</Badge>
        <span className="text-[12.5px] text-[var(--sm-text-muted)]">
          近 {summary.days} 天累计 {summary.totalEvents.toLocaleString()} 事件 · 异常{' '}
          {summary.openErrors} · 反馈 {summary.openFeedback}
        </span>
      </div>

      {/* Daily trend bar strip */}
      <div className="space-y-2">
        <div className="flex items-center justify-between text-[12px] text-[var(--sm-text-muted)]">
          <span className="font-medium text-[var(--sm-text)]">每日活跃与事件趋势（UTC）</span>
          <span>峰值 {maxDaily} 事件/日</span>
        </div>
        <div className="flex h-28 items-end gap-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 pt-4 pb-2">
          {summary.daily.map((d) => {
            const pct = d.events > 0 ? Math.max(8, Math.round((d.events / maxDaily) * 100)) : 2;
            return (
              <div
                key={d.day}
                className="group flex h-full flex-1 flex-col items-center justify-end gap-1"
              >
                <div
                  title={`${d.day} · 活跃 ${d.activeUsers} 人 · ${d.events} 事件`}
                  className="w-full rounded-t-[2px] bg-[var(--sm-accent-text)] opacity-80 transition-opacity group-hover:opacity-100"
                  style={{ height: `${pct}%` }}
                />
              </div>
            );
          })}
        </div>
        {summary.daily.length > 0 ? (
          <div className="flex justify-between font-mono text-[11px] text-[var(--sm-text-muted)]">
            <span>{summary.daily[0]?.day}</span>
            <span>{summary.daily[summary.daily.length - 1]?.day}</span>
          </div>
        ) : null}
      </div>

      {/* Version adoption matrix */}
      <div className="space-y-2">
        <div className="text-[12.5px] font-semibold text-[var(--sm-text)]">版本分布与采用率</div>
        {summary.versions.length === 0 ? (
          <div className="text-[12px] text-[var(--sm-text-muted)]">暂无带版本号的上报记录</div>
        ) : (
          <div className="overflow-x-auto border-y border-[var(--sm-hairline)]">
            <table className="w-full min-w-[520px] border-collapse text-left text-[12.5px]">
              <thead>
                <tr className="border-b border-[var(--sm-hairline)] text-[11.5px] text-[var(--sm-text-muted)]">
                  <th className="py-1.5 pr-3 font-medium">版本</th>
                  <th className="px-3 py-1.5 font-medium">渠道</th>
                  <th className="px-3 py-1.5 font-medium text-right">活跃用户</th>
                  <th className="px-3 py-1.5 font-medium text-right">事件数</th>
                  <th className="py-1.5 pl-3 font-medium">占比</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--sm-hairline)]">
                {summary.versions.map((v) => (
                  <tr key={`${v.version}-${v.channel}`}>
                    <td className="py-2 pr-3 font-mono font-medium text-[var(--sm-text)]">
                      {v.version}
                    </td>
                    <td className="px-3 py-2">
                      <Badge tone="neutral">{v.channel}</Badge>
                    </td>
                    <td className="px-3 py-2 text-right font-mono">{v.activeUsers}</td>
                    <td className="px-3 py-2 text-right font-mono">{v.events}</td>
                    <td className="py-2 pl-3">
                      <div className="flex items-center gap-2">
                        <div className="h-1.5 w-24 overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                          <div
                            className="h-full rounded-full bg-[var(--sm-tint-emerald-fg)]"
                            style={{ width: `${Math.min(100, Math.max(2, v.sharePercent))}%` }}
                          />
                        </div>
                        <span className="font-mono text-[11.5px] text-[var(--sm-text-muted)]">
                          {v.sharePercent.toFixed(1)}%
                        </span>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        <BreakdownList title="运行平台分布" items={summary.platforms} />
        <BreakdownList title="高频事件 Top 15" items={summary.topEvents} />
        <BreakdownList title="高频页面路径" items={summary.topPaths} />
      </div>
    </div>
  );
}
