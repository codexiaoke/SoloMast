import type { DeploymentRecord, ProjectEnvironments } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { ChevronIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { deploymentPageSize } from '../../api/use-environments';
import { checkLabel, reportTime, ServiceDetails } from './service-details';

interface Props {
  projectId: string;
  data: ProjectEnvironments;
  history: string;
  offset: number;
  onChange: (history: string, offset?: number) => void;
}

export function DeploymentHistory({ projectId, data, history, offset, onChange }: Props) {
  return (
    <section className="min-w-0 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <PopoverSelect
          ariaLabel="按服务筛选发布记录"
          compact
          value={history}
          className="max-w-[min(100%,320px)] [&>button]:max-w-[100%]"
          options={[
            { id: 'all', label: '全部服务' },
            ...data.services.map((row) => ({
              id: row.id,
              label: `${row.environment} · ${row.service}`,
            })),
          ]}
          onChange={(value) => onChange(value)}
        />
        {(offset > 0 || data.hasMore) && (
          <div className="flex items-center gap-2 text-xs text-[var(--sm-text-muted)]">
            <Button
              variant="ghost"
              size="sm"
              disabled={offset === 0}
              onClick={() => onChange(history, Math.max(0, offset - deploymentPageSize))}
            >
              上一页
            </Button>
            <span>第 {Math.floor(offset / deploymentPageSize) + 1} 页</span>
            <Button
              variant="ghost"
              size="sm"
              disabled={!data.hasMore}
              onClick={() => onChange(history, offset + deploymentPageSize)}
            >
              下一页
            </Button>
          </div>
        )}
      </div>
      {data.deployments.length ? (
        <div className="divide-y divide-[var(--sm-hairline)]">
          {data.deployments.map((record) => (
            <DeploymentEntry key={record.id} projectId={projectId} row={record} />
          ))}
        </div>
      ) : (
        <EmptyState
          title="暂无发布记录"
          description="Agent 回报发布或回滚结果后，这里会显示版本变化和执行详情。"
        />
      )}
    </section>
  );
}

function DeploymentEntry({ row, projectId }: { row: DeploymentRecord; projectId: string }) {
  const info = row.snapshot;
  const success = row.result === 'succeeded';
  const actor = row.source === 'solomast' ? 'SoloMast' : `Agent · ${row.agentName}`;
  return (
    <details className="group min-w-0 py-1 text-[13px] [overflow-wrap:anywhere]">
      <summary className="flex cursor-pointer list-none items-start gap-2 rounded-md px-2 py-3 hover:bg-[var(--sm-bg-hover)] [&::-webkit-details-marker]:hidden">
        <ChevronIcon className="mt-1 shrink-0 text-[var(--sm-text-muted)] group-open:rotate-90" />
        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <span className="font-medium">
              {info.environment} · {info.service}
            </span>
            <Badge tone={success ? 'ok' : 'error'}>
              {row.action === 'deploy' ? '发布' : '回滚'}
              {success ? '成功' : '失败'}
            </Badge>
            <span className="sm-mono text-xs">
              {row.fromVersion || '原版本未知'} {success ? '→' : '尝试切换至'} {row.targetVersion}
            </span>
          </div>
          <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-[var(--sm-text-muted)]">
            <time dateTime={row.occurredAt}>{reportTime(row.occurredAt)}</time>
            <span>{actor}</span>
            {info.device && (
              <span>
                {info.device}
                {info.port ? ` · ${info.port}` : ''}
              </span>
            )}
          </div>
          {!success && (
            <p className="whitespace-pre-wrap text-[12.5px] text-[var(--sm-tint-coral-fg)]">
              {row.failureReason}
            </p>
          )}
        </div>
      </summary>
      <div className="space-y-3 rounded-lg bg-[var(--sm-bg-well)] p-4">
        {row.notes && <p className="whitespace-pre-wrap leading-relaxed">{row.notes}</p>}
        <ServiceDetails location={info} commit={row.commit} snapshot />
        {info.checkedAt ? (
          <p className="text-xs text-[var(--sm-text-muted)]">
            {checkLabel(info)} · {reportTime(info.checkedAt)}
          </p>
        ) : (
          <p className="text-xs text-[var(--sm-text-muted)]">本次操作未附检查结果</p>
        )}
        {(info.iterationId || info.milestoneId || info.items.length > 0) && (
          <div className="flex flex-wrap gap-x-5 gap-y-2 border-t border-[var(--sm-hairline)] pt-3 text-xs text-[var(--sm-tint-indigo-fg)] [&_a:hover]:underline">
            {info.iterationId && (
              <Link
                to="/projects/$projectId/iterations"
                params={{ projectId }}
                search={{ iteration: info.iterationId }}
              >
                迭代 · {info.iterationTitle}
              </Link>
            )}
            {info.milestoneId && (
              <Link
                to="/projects/$projectId/iterations"
                params={{ projectId }}
                search={{ plan: 'milestones' }}
                hash={info.milestoneId}
              >
                里程碑 · {info.milestoneTitle}
              </Link>
            )}
            {info.items.map((item) => (
              <Link
                key={item.id}
                to="/projects/$projectId/work-items"
                params={{ projectId }}
                search={{ item: item.id }}
              >
                工作项 · {item.title}
              </Link>
            ))}
          </div>
        )}
      </div>
    </details>
  );
}
