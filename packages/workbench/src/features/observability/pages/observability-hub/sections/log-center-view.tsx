import type { LogEntryItem, LogLevel } from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../../core/workspace-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Badge, PropPill, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState, SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import {
  LOG_INPUT_CLS,
  useLogProjects,
  useLogSources,
  useWorkspaceLogs,
} from '../../../api/use-logs';
import { LogSourceModal } from '../dialogs/log-source-modal';

type LevelFilter = 'all' | LogLevel;

const LEVEL_TONES: Record<LogLevel, SemanticTone> = {
  debug: 'neutral',
  info: 'accent',
  warn: 'warn',
  error: 'error',
  fatal: 'error',
};

/** Unified structured log center with server-side secret redaction, multi-filter search, and trace drilldown (PRD §7.9). */
export function LogCenterView() {
  const { workspace } = useWorkspace();
  const [projectId, setProjectId] = useState('');
  const [level, setLevel] = useState<LevelFilter>('all');
  const [environment, setEnvironment] = useState('');
  const [traceId, setTraceId] = useState('');
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState<LogEntryItem | null>(null);
  const [sourceModalOpen, setSourceModalOpen] = useState(false);

  const projectsQ = useLogProjects(workspace.id);
  const sourcesQ = useLogSources(workspace.id);
  const logsQ = useWorkspaceLogs(workspace.id, {
    projectId: projectId || undefined,
    level,
    environment: environment.trim() || undefined,
    traceId: traceId.trim() || undefined,
    q: query.trim() || undefined,
    limit: 50,
  });

  const projects = projectsQ.data ?? [];
  const sources = sourcesQ.data ?? [];
  const entries = logsQ.data?.items ?? [];
  const counts = logsQ.data?.counts;

  return (
    <PageShell
      title="日志中心"
      actions={
        <div className="flex items-center gap-2">
          <Button variant="secondary" onClick={() => setSourceModalOpen(true)}>
            上报密钥与接入
          </Button>
          <Button size="sm" variant="ghost" onClick={() => void logsQ.refetch()}>
            刷新
          </Button>
        </div>
      }
    >
      {/* Single hairline summary strip */}
      <div className="flex flex-wrap items-center gap-2.5 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
        <span className="font-semibold text-[var(--sm-text)]">结构化脱敏日志</span>
        <Badge tone="ok">服务端自动脱敏已启用</Badge>
        <span className="text-[12.5px] text-[var(--sm-text-muted)]">
          已接入 {sources.length} 个项目 · 命中 {logsQ.data?.total ?? 0} 条（ERROR{' '}
          {(counts?.error ?? 0) + (counts?.fatal ?? 0)} / WARN {counts?.warn ?? 0}）
        </span>
      </div>

      {/* Filter toolbar */}
      <div className="flex flex-wrap items-center gap-2">
        <PopoverSelect
          ariaLabel="按项目筛选日志"
          prefixLabel="项目"
          value={projectId}
          options={[
            { id: '', label: '全部项目' },
            ...projects.map((p) => ({ id: p.id, label: p.name })),
          ]}
          onChange={setProjectId}
        />
        <SegmentedControl<LevelFilter>
          ariaLabel="日志级别"
          value={level}
          options={[
            { id: 'all', label: '全部', count: logsQ.data?.total ?? 0 },
            { id: 'error', label: 'ERROR', count: counts?.error ?? 0 },
            { id: 'warn', label: 'WARN', count: counts?.warn ?? 0 },
            { id: 'info', label: 'INFO', count: counts?.info ?? 0 },
            { id: 'debug', label: 'DEBUG' },
          ]}
          onChange={setLevel}
        />
        <input
          type="search"
          autoComplete="off"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="搜索消息、服务名…"
          className={`${LOG_INPUT_CLS} max-w-[220px]`}
        />
        <input
          type="search"
          autoComplete="off"
          value={traceId}
          onChange={(e) => setTraceId(e.target.value)}
          placeholder="Trace ID 精准追踪…"
          className={`${LOG_INPUT_CLS} max-w-[180px] font-mono`}
        />
        <input
          type="search"
          autoComplete="off"
          value={environment}
          onChange={(e) => setEnvironment(e.target.value)}
          placeholder="环境（如 production）"
          className={`${LOG_INPUT_CLS} max-w-[160px]`}
        />
      </div>

      {/* Tabular structured log stream */}
      {entries.length === 0 ? (
        <EmptyState
          title="暂无匹配的结构化日志"
          description="点击右上角「上报密钥与接入」获取项目专属 Log Key，即可通过 HTTP 批量写入自动脱敏日志。"
          action={
            <Button variant="secondary" onClick={() => setSourceModalOpen(true)}>
              配置日志上报源
            </Button>
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {entries.map((entry) => (
            <button
              key={entry.id}
              type="button"
              onClick={() => setSelected(entry)}
              className="flex w-full cursor-pointer flex-col gap-1 px-2 py-2.5 text-left transition-colors hover:bg-[var(--sm-bg-hover)]"
            >
              <div className="flex flex-wrap items-center gap-1.5">
                <Badge tone={LEVEL_TONES[entry.level]}>{entry.level.toUpperCase()}</Badge>
                <span className="font-mono text-[11.5px] text-[var(--sm-text-muted)]">
                  {new Date(entry.occurredAt).toLocaleString()}
                </span>
                <PropPill>{entry.projectName}</PropPill>
                <PropPill mono>{entry.service}</PropPill>
                <PropPill>{entry.environment}</PropPill>
                {entry.traceId ? <PropPill mono>trace:{entry.traceId}</PropPill> : null}
                {entry.redacted ? <Badge tone="ok">已脱敏</Badge> : null}
              </div>
              <div className="line-clamp-2 font-mono text-[12px] leading-relaxed text-[var(--sm-text)]">
                {entry.message}
              </div>
            </button>
          ))}
        </div>
      )}

      {/* Detail drawer */}
      <Drawer
        open={Boolean(selected)}
        onClose={() => setSelected(null)}
        title="日志上下文详情"
        subtitle={selected ? `${selected.projectName} · ${selected.service}` : undefined}
      >
        {selected ? (
          <div className="space-y-4 text-[12.5px]">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={LEVEL_TONES[selected.level]}>{selected.level.toUpperCase()}</Badge>
              <PropPill>{selected.environment}</PropPill>
              {selected.releaseVersion ? <PropPill mono>{selected.releaseVersion}</PropPill> : null}
              {selected.redacted ? <Badge tone="ok">已自动脱敏</Badge> : null}
            </div>
            {selected.traceId ? (
              <div className="flex items-center justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2">
                <span className="font-mono text-[12px] text-[var(--sm-text)]">
                  Trace: {selected.traceId}
                </span>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setTraceId(selected.traceId);
                    setSelected(null);
                  }}
                >
                  按此 Trace 过滤
                </Button>
              </div>
            ) : null}
            <div className="space-y-1">
              <div className="text-[11.5px] font-medium text-[var(--sm-text-muted)]">日志正文</div>
              <pre className="whitespace-pre-wrap break-all rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 font-mono text-[12px] text-[var(--sm-text)]">
                {selected.message}
              </pre>
            </div>
            <div className="space-y-1">
              <div className="text-[11.5px] font-medium text-[var(--sm-text-muted)]">
                结构化属性（JSON）
              </div>
              <pre className="overflow-x-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 font-mono text-[11.5px] text-[var(--sm-text-muted)]">
                {JSON.stringify(selected.attrs ?? {}, null, 2)}
              </pre>
            </div>
          </div>
        ) : null}
      </Drawer>

      <LogSourceModal
        open={sourceModalOpen}
        workspaceId={workspace.id}
        projects={projects}
        initialProjectId={projectId || undefined}
        onClose={() => setSourceModalOpen(false)}
      />
    </PageShell>
  );
}
