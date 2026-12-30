import type { BackupSnapshotRecord, LogEntryRecord } from '../../../../../core/platform-store';
import { DistributionBar } from '../../../../../shared/components/charts/progress-charts';
import { CheckCircleIcon, SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import type { LogLevelFilter } from '../use-observability-page';

const LEVEL_TONES: Record<LogEntryRecord['level'], SemanticTone> = {
  INFO: 'neutral',
  WARN: 'warn',
  ERROR: 'error',
};

export interface LogsPanelProps {
  allLogs: readonly LogEntryRecord[];
  logs: readonly LogEntryRecord[];
  level: LogLevelFilter;
  query: string;
  onLevelChange: (next: LogLevelFilter) => void;
  onQueryChange: (next: string) => void;
}

/** On-demand redacted log reader highlighting severity distribution and masked secrets. */
export function LogsPanel({
  allLogs,
  logs,
  level,
  query,
  onLevelChange,
  onQueryChange,
}: LogsPanelProps) {
  const segments = [
    {
      id: 'info',
      label: 'INFO',
      count: allLogs.filter((l) => l.level === 'INFO').length,
      tone: 'indigo' as const,
    },
    {
      id: 'warn',
      label: 'WARN',
      count: allLogs.filter((l) => l.level === 'WARN').length,
      tone: 'amber' as const,
    },
    {
      id: 'error',
      label: 'ERROR',
      count: allLogs.filter((l) => l.level === 'ERROR').length,
      tone: 'coral' as const,
    },
  ];

  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="按需脱敏日志读取"
        subtitle="所有令牌、密码与数据库连接串在服务端出流前统一脱敏，不常驻推送节省低配主机流量"
        badge={<Badge tone="ok">自动密钥脱敏已开启</Badge>}
      />

      <DistributionBar segments={segments} />

      <div className="flex flex-col gap-2.5 lg:flex-row lg:items-center lg:justify-between">
        <SegmentedControl
          ariaLabel="按日志级别筛选"
          value={level}
          onChange={onLevelChange}
          options={[
            { id: 'ALL', label: '全部', count: allLogs.length },
            { id: 'INFO', label: 'INFO' },
            { id: 'WARN', label: 'WARN' },
            { id: 'ERROR', label: 'ERROR' },
          ]}
        />

        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 lg:w-72">
          <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="过滤来源、节点或关键字…"
            aria-label="搜索脱敏日志"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>

      <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-code)]">
        {logs.map((entry) => (
          <div key={entry.id} className="space-y-1 px-3 py-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={LEVEL_TONES[entry.level]}>{entry.level}</Badge>
              <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                {entry.timestamp}
              </span>
              <PropPill mono>{entry.source}</PropPill>
              <PropPill mono>{entry.host}</PropPill>
              {entry.redacted ? <Badge tone="ok">已脱敏</Badge> : null}
            </div>
            <p className="sm-mono break-all text-[11.5px] leading-[1.55] text-[var(--sm-text)]">
              {entry.message}
            </p>
          </div>
        ))}
      </div>
    </SurfaceCard>
  );
}

export interface BackupsPanelProps {
  backups: readonly BackupSnapshotRecord[];
  onCreateBackup: (kind: 'project_db' | 'panel_restore_point') => void;
}

/** Local & S3 verified backups paired with independent panel upgrade restore points. */
export function BackupsPanel({ backups, onCreateBackup }: BackupsPanelProps) {
  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="本地 / S3 备份与主面板恢复点"
        subtitle="主面板升级前自动创建恢复点；即使网页无法打开也可通过本机 CLI 回退面板，且不影响已部署业务"
        action={
          <>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => onCreateBackup('panel_restore_point')}
            >
              创建面板恢复点
            </Button>
            <Button variant="primary" size="sm" onClick={() => onCreateBackup('project_db')}>
              立即备份并传 S3
            </Button>
          </>
        }
      />

      <div className="divide-y divide-[var(--sm-hairline)]">
        {backups.map((item) => (
          <div key={item.id} className="flex flex-wrap items-start justify-between gap-3 py-3">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={item.kind === 'panel_restore_point' ? 'accent' : 'ok'}>
                  {item.kind === 'panel_restore_point' ? '系统恢复点' : '业务库快照'}
                </Badge>
                <span className="text-[13px] font-semibold text-[var(--sm-text)]">
                  {item.target}
                </span>
              </div>
              <p className="text-[12px] text-[var(--sm-text-muted)]">{item.note}</p>
              <div className="flex flex-wrap items-center gap-1.5">
                <PropPill>{item.storage}</PropPill>
                <PropPill mono>{item.sizeLabel}</PropPill>
                <PropPill mono>{item.checksum}</PropPill>
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-2 text-[11.5px] text-[var(--sm-tint-emerald-fg)]">
              <CheckCircleIcon size={13} />
              <span>校验一致 · {item.createdAt}</span>
            </div>
          </div>
        ))}
      </div>
    </SurfaceCard>
  );
}
