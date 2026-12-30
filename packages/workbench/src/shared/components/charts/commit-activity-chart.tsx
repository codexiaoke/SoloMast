import { useMemo, useState } from 'react';

import { cn } from '../../lib/cn';

export interface CommitDayPoint {
  date: string;
  count: number;
}

export interface CommitRecordItem {
  hash: string;
  branch: string;
  message: string;
  additions: number;
  deletions: number;
  date: string;
  agoLabel: string;
}

export interface CommitActivityChartProps {
  /** Deterministic seed used to synthesize preview commit history until live Git sync lands. */
  seed: string;
  repoLabel: string;
  branch?: string;
  commits?: readonly CommitRecordItem[];
  onManageSources?: () => void;
}

type ChartMode = 'heatmap' | 'bars';

const TOTAL_WEEKS = 22;
const TOTAL_DAYS = TOTAL_WEEKS * 7;

function buildPrototypeSeries(seed: string): CommitDayPoint[] {
  let hash = 2166136261;
  for (let i = 0; i < seed.length; i += 1) {
    hash ^= seed.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  const nextRand = () => {
    hash ^= hash << 13;
    hash ^= hash >>> 17;
    hash ^= hash << 5;
    return ((hash >>> 0) % 1000) / 1000;
  };

  const today = new Date();
  const points: CommitDayPoint[] = [];
  for (let offset = TOTAL_DAYS - 1; offset >= 0; offset -= 1) {
    const d = new Date(today);
    d.setDate(today.getDate() - offset);
    const iso = d.toISOString().slice(0, 10);
    const r = nextRand();
    let count = 0;
    if (offset === 0) count = 5;
    else if (offset === 1) count = 4;
    else if (offset === 2) count = 6;
    else if (r > 0.87) count = 5 + Math.floor(nextRand() * 4);
    else if (r > 0.65) count = 2 + Math.floor(nextRand() * 3);
    else if (r > 0.45) count = 1;
    points.push({ date: iso, count });
  }
  return points;
}

function buildDefaultCommits(
  branch: string,
  series: readonly CommitDayPoint[],
): CommitRecordItem[] {
  const d0 = series[series.length - 1]?.date ?? '2026-12-30';
  const d1 = series[series.length - 2]?.date ?? '2026-12-29';
  const d2 = series[series.length - 3]?.date ?? '2026-12-28';
  return [
    {
      hash: 'a4c91f2',
      branch,
      message: 'feat(core): 补齐核心回归用例与结果校验逻辑',
      additions: 186,
      deletions: 42,
      date: d0,
      agoLabel: '12 分钟前',
    },
    {
      hash: '8d2e0b7',
      branch: 'main',
      message: 'fix(runner): 修复流式响应空分片导致校验偶发中断',
      additions: 48,
      deletions: 19,
      date: d1,
      agoLabel: '昨天 21:40',
    },
    {
      hash: '5f10c3e',
      branch: 'main',
      message: 'perf(report): 优化摘要导出速度与并发队列调度',
      additions: 94,
      deletions: 67,
      date: d2,
      agoLabel: '2 天前',
    },
  ];
}

function heatFill(count: number): string {
  if (count === 0) return 'var(--sm-bg-pill)';
  if (count <= 1) return 'color-mix(in srgb, var(--sm-chart-emerald) 28%, var(--sm-bg-stage))';
  if (count <= 3) return 'color-mix(in srgb, var(--sm-chart-emerald) 52%, var(--sm-bg-stage))';
  if (count <= 5) return 'color-mix(in srgb, var(--sm-chart-emerald) 78%, var(--sm-bg-stage))';
  return 'var(--sm-chart-emerald)';
}

/**
 * Paired repository commit visualization: compact 22-week SVG heatmap (or 30-day bar trend)
 * on the left alongside recent commit diff summaries on the right, linked by date click.
 */
export function CommitActivityChart({
  seed,
  repoLabel,
  branch = 'main',
  commits,
  onManageSources,
}: CommitActivityChartProps) {
  const [mode, setMode] = useState<ChartMode>('heatmap');
  const [hovered, setHovered] = useState<CommitDayPoint | null>(null);
  const [selectedDate, setSelectedDate] = useState<string | null>(null);

  const series = useMemo(() => buildPrototypeSeries(seed), [seed]);
  const commitList = useMemo(
    () => (commits && commits.length > 0 ? commits : buildDefaultCommits(branch, series)),
    [branch, commits, series],
  );
  const last30 = useMemo(() => series.slice(-30), [series]);
  const totalCommits = useMemo(() => series.reduce((sum, p) => sum + p.count, 0), [series]);
  const weekCommits = useMemo(
    () => series.slice(-7).reduce((sum, p) => sum + p.count, 0),
    [series],
  );
  const activeDays = useMemo(() => series.filter((p) => p.count > 0).length, [series]);
  const maxBar = useMemo(() => Math.max(4, ...last30.map((p) => p.count)), [last30]);

  const monthMarkers = useMemo(() => {
    const markers: { week: number; label: string }[] = [];
    let lastMonth = '';
    let lastCol = -10;
    for (let w = 0; w < TOTAL_WEEKS; w += 1) {
      const first = series[w * 7];
      if (!first) continue;
      const label = `${Number.parseInt(first.date.slice(5, 7), 10)}月`;
      if (label !== lastMonth && w - lastCol >= 3) {
        markers.push({ week: w, label });
        lastMonth = label;
        lastCol = w;
      }
    }
    return markers;
  }, [series]);

  const visibleCommits = selectedDate
    ? commitList.filter((c) => c.date === selectedDate)
    : commitList.slice(0, 3);

  const toggleDate = (iso: string) => {
    setSelectedDate((prev) => (prev === iso ? null : iso));
  };

  return (
    <section className="space-y-3 border-t border-[var(--sm-hairline)] pt-5">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-baseline gap-3">
          <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">代码仓库提交情况</h2>
          <span className="text-[12px] text-[var(--sm-text-muted)]">
            近 {TOTAL_WEEKS} 周{' '}
            <strong className="sm-mono font-semibold text-[var(--sm-text)]">{totalCommits}</strong>{' '}
            次提交 · 本周{' '}
            <strong className="sm-mono font-semibold text-[var(--sm-text)]">{weekCommits}</strong>{' '}
            次 · 活跃{' '}
            <strong className="sm-mono font-semibold text-[var(--sm-text)]">{activeDays}</strong> 天
          </span>
        </div>

        <div className="flex items-center gap-2">
          {hovered ? (
            <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
              {hovered.date} · {hovered.count} 次提交
            </span>
          ) : null}
          {selectedDate ? (
            <button
              type="button"
              onClick={() => setSelectedDate(null)}
              className="cursor-pointer rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2 py-0.5 text-[11.5px] text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
            >
              清除日期筛选
            </button>
          ) : null}
          <div className="inline-flex rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5 text-[11.5px]">
            {(
              [
                { id: 'heatmap', label: '热力图' },
                { id: 'bars', label: '近 30 天' },
              ] as const
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                aria-pressed={mode === opt.id}
                onClick={() => setMode(opt.id)}
                className={cn(
                  'cursor-pointer rounded-[4px] px-2.5 py-0.5 font-medium transition-colors',
                  mode === opt.id
                    ? 'bg-[var(--sm-bg-stage)] text-[var(--sm-text)] shadow-xs'
                    : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
                )}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 items-start gap-5 lg:grid-cols-[316px_minmax(0,1fr)]">
        <div className="space-y-2 overflow-x-auto">
          {mode === 'heatmap' ? (
            <div className="inline-flex items-start gap-1.5">
              <div className="grid grid-rows-7 gap-[3px] pt-[16px] text-[10px] leading-[10.5px] text-[var(--sm-text-muted)]">
                <span>一</span>
                <span aria-hidden="true" />
                <span>三</span>
                <span aria-hidden="true" />
                <span>五</span>
                <span aria-hidden="true" />
                <span aria-hidden="true" />
              </div>

              <div className="space-y-1">
                <div className="relative h-3 text-[10px] leading-none text-[var(--sm-text-muted)]">
                  {monthMarkers.map((m) => (
                    <span
                      key={`${m.week}-${m.label}`}
                      className="absolute top-0 whitespace-nowrap"
                      style={{ left: `${m.week * 13.5}px` }}
                    >
                      {m.label}
                    </span>
                  ))}
                </div>

                <div className="grid grid-flow-col grid-rows-7 gap-[3px]">
                  {series.map((day) => {
                    const active = selectedDate === day.date || hovered?.date === day.date;
                    return (
                      <button
                        key={day.date}
                        type="button"
                        aria-label={`${day.date}，${day.count} 次提交`}
                        aria-pressed={selectedDate === day.date}
                        onMouseEnter={() => setHovered(day)}
                        onMouseLeave={() => setHovered(null)}
                        onFocus={() => setHovered(day)}
                        onBlur={() => setHovered(null)}
                        onClick={() => toggleDate(day.date)}
                        className={cn(
                          'h-[10.5px] w-[10.5px] cursor-pointer rounded-[2.5px] transition-opacity',
                          active && 'ring-1 ring-[var(--sm-text)]',
                        )}
                        style={{ backgroundColor: heatFill(day.count) }}
                      />
                    );
                  })}
                </div>
              </div>
            </div>
          ) : (
            <div className="flex h-[108px] w-[316px] items-end gap-[3px] pt-2">
              {last30.map((day) => {
                const pct =
                  day.count === 0 ? 5 : Math.max(12, Math.round((day.count / maxBar) * 100));
                const active = selectedDate === day.date || hovered?.date === day.date;
                return (
                  <button
                    key={day.date}
                    type="button"
                    aria-label={`${day.date}，${day.count} 次提交`}
                    aria-pressed={selectedDate === day.date}
                    onMouseEnter={() => setHovered(day)}
                    onMouseLeave={() => setHovered(null)}
                    onFocus={() => setHovered(day)}
                    onBlur={() => setHovered(null)}
                    onClick={() => toggleDate(day.date)}
                    className="flex h-full min-w-0 flex-1 cursor-pointer items-end"
                  >
                    <span
                      className="block w-full rounded-t-[2px] transition-all"
                      style={{
                        height: `${pct}%`,
                        backgroundColor:
                          day.count === 0
                            ? 'var(--sm-bg-pill)'
                            : active
                              ? 'var(--sm-chart-indigo)'
                              : 'var(--sm-chart-emerald)',
                      }}
                    />
                  </button>
                );
              })}
            </div>
          )}

          <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
            {onManageSources ? (
              <button
                type="button"
                onClick={onManageSources}
                className="sm-mono truncate cursor-pointer text-left hover:text-[var(--sm-text)] hover:underline"
              >
                {repoLabel} · {branch}
              </button>
            ) : (
              <span className="sm-mono truncate">
                {repoLabel} · {branch}
              </span>
            )}
            {mode === 'heatmap' ? (
              <span className="inline-flex shrink-0 items-center gap-1" aria-hidden="true">
                <span>少</span>
                {[0, 1, 3, 5, 8].map((lvl) => (
                  <span
                    key={lvl}
                    className="inline-block h-2.5 w-2.5 rounded-[2px]"
                    style={{ backgroundColor: heatFill(lvl) }}
                  />
                ))}
                <span>多</span>
              </span>
            ) : null}
          </div>
        </div>

        <div className="min-w-0 divide-y divide-[var(--sm-hairline)]">
          {visibleCommits.length === 0 ? (
            <p className="py-3 text-[12.5px] text-[var(--sm-text-muted)]">
              {selectedDate} 当天暂无详细提交摘要，点击「清除日期筛选」可查看最近提交。
            </p>
          ) : (
            visibleCommits.map((c) => (
              <div
                key={c.hash}
                className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-3 py-2 first:pt-0 last:pb-0"
              >
                <div className="min-w-0">
                  <div className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                    {c.message}
                  </div>
                  <div className="mt-0.5 flex items-center gap-2 overflow-hidden whitespace-nowrap text-[11.5px] text-[var(--sm-text-muted)]">
                    <span className="sm-mono">{c.hash}</span>
                    <span className="sm-mono rounded-full border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-1.5 py-0 text-[10.5px]">
                      {c.branch}
                    </span>
                    <span>{c.agoLabel}</span>
                  </div>
                </div>
                <div className="sm-mono shrink-0 text-[11.5px]">
                  <span className="text-[var(--sm-diff-add-fg)]">+{c.additions}</span>
                  <span className="ml-1.5 text-[var(--sm-diff-del-fg)]">-{c.deletions}</span>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </section>
  );
}
