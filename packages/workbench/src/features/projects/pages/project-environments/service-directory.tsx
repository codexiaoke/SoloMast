import type { EnvironmentService } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { ChevronIcon, ClockIcon, ServerIcon } from '../../../../shared/components/icons/glyphs';
import { cn } from '../../../../shared/lib/cn';
import { ServiceAddress } from '../../components/environment-links';
import { checkLabel, reportTime, ServiceDetails } from './service-details';

interface Props {
  projectId: string;
  services: EnvironmentService[];
}

export function ServiceDirectory({ projectId, services }: Props) {
  const groups = new Map<string, EnvironmentService[]>();
  for (const service of services) {
    const group = groups.get(service.environment);
    if (group) group.push(service);
    else groups.set(service.environment, [service]);
  }
  return (
    <div className="space-y-6">
      <p className="text-xs text-[var(--sm-text-muted)]">
        版本和检查结果来自 Agent 回报，SoloMast 尚未接入实时监测。
      </p>
      {Array.from(groups, ([name, rows]) => (
        <section key={name} className="min-w-0 space-y-2">
          <h2 className="flex items-center gap-2 text-[14px] font-semibold">
            <ServerIcon size={15} className="shrink-0 text-[var(--sm-text-muted)]" />
            <span className="[overflow-wrap:anywhere]">{name}</span>
            <span className="shrink-0 text-xs font-normal text-[var(--sm-text-muted)]">
              {rows.length} 个服务
            </span>
          </h2>
          <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)]">
            {rows.map((row) => (
              <ServiceRow key={row.id} row={row} projectId={projectId} />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function ServiceRow({ projectId, row }: { projectId: string; row: EnvironmentService }) {
  const [expanded, setExpanded] = useState(false);
  const failed = row.lastResult === 'failed';
  return (
    <article className="min-w-0 text-[12.5px] [overflow-wrap:anywhere]">
      <div className="grid grid-cols-2 items-center gap-x-4 gap-y-3 px-4 py-3 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,1.1fr)_112px]">
        <div className="min-w-0 space-y-1">
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={`service-${row.id}`}
            className="flex max-w-full cursor-pointer items-center gap-1.5 text-left text-[13px] font-medium hover:text-[var(--sm-tint-indigo-fg)]"
            onClick={() => setExpanded(!expanded)}
          >
            <ChevronIcon
              direction={expanded ? 'down' : 'right'}
              className="shrink-0 text-[var(--sm-text-muted)]"
            />
            {row.service}
          </button>
          <div className="pl-[19px]">
            {row.url ? (
              <ServiceAddress url={row.url} />
            ) : (
              <span className="text-xs text-[var(--sm-text-muted)]">未登记地址</span>
            )}
          </div>
        </div>
        <div className="min-w-0 space-y-1">
          <p className="flex flex-wrap items-baseline gap-x-2">
            <span className="text-xs text-[var(--sm-text-muted)]">运行版本</span>
            <span className="sm-mono">{row.currentVersion || '未知'}</span>
          </p>
          <p className="text-xs text-[var(--sm-text-muted)]">
            {row.device || '未登记设备'}
            {row.port ? ` · ${row.port}` : ''}
          </p>
        </div>
        <div className="min-w-0 space-y-1">
          <p
            className={cn(
              'text-xs',
              (!row.checkedAt || row.health === 'unknown') && 'text-[var(--sm-text-muted)]',
              row.health === 'unavailable' && 'text-[var(--sm-tint-coral-fg)]',
              row.health === 'degraded' && 'text-[var(--sm-tint-amber-fg)]',
            )}
          >
            {checkLabel(row)}
          </p>
          {row.checkedAt && (
            <p className="text-[11.5px] text-[var(--sm-text-muted)]">
              {reportTime(row.checkedAt)} · {row.checkedBy}
            </p>
          )}
        </div>
        <div className="min-w-0 space-y-1 text-right">
          <Link
            to="/projects/$projectId/envs"
            params={{ projectId }}
            search={{ history: row.id }}
            aria-label={`${row.environment} · ${row.service}的发布记录`}
            className="inline-flex items-center gap-1.5 text-xs text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
          >
            <ClockIcon size={13} />
            发布记录
          </Link>
          {failed && (
            <p className="text-xs text-[var(--sm-tint-coral-fg)]">
              {row.lastTarget} {row.lastAction === 'rollback' ? '回滚' : '发布'}失败
            </p>
          )}
        </div>
      </div>
      <div
        hidden={!expanded}
        id={`service-${row.id}`}
        className="space-y-3 bg-[var(--sm-bg-well)] px-4 py-3"
      >
        <ServiceDetails location={row} commit={row.commit} />
        <Link
          to="/settings"
          search={{ tab: 'configs', projectId, configScope: row.id }}
          className="inline-flex text-xs text-[var(--sm-tint-indigo-fg)] hover:underline"
        >
          查看服务配置
        </Link>
        <p className="text-xs text-[var(--sm-text-muted)]">
          最近回报 · {row.agentName} · {reportTime(row.updatedAt)}
        </p>
      </div>
    </article>
  );
}
