import type { ProjectMemory } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useWorkspace } from '../../../../../core/workspace-context';
import {
  AlertIcon,
  BranchIcon,
  ChevronIcon,
  ClockIcon,
  FileTextIcon,
  LockIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { cn } from '../../../../../shared/lib/cn';
import {
  briefFields,
  fromAgent,
  memoryAuthor,
  memoryDate,
  memoryPreview,
  memoryTitle,
  outcomes,
  readBrief,
  syncLabels,
} from '../project-memory';
import { ProjectMarkdown } from './project-markdown';

const labels = {
  handoff: '交接简报',
  decision: '决策记录',
  idea_origin: '原始想法',
  research_report: '调研报告',
  note: '项目笔记',
};

export function MemoryByline({ row }: { row: ProjectMemory }) {
  const { user } = useWorkspace();
  return (
    <div className="flex flex-wrap items-center gap-1.5 text-[12px] text-[var(--sm-text-muted)]">
      <span className="max-w-full truncate" title={row.createdBy}>
        {memoryAuthor(row, user?.id)}
      </span>
      <span>·</span>
      <time dateTime={row.createdAt}>{memoryDate(row.createdAt)}</time>
    </div>
  );
}

function State({ row }: { row: ProjectMemory }) {
  if (row.kind === 'decision' && (row.confirmed || fromAgent(row))) {
    const choice = outcomes.find((o) => o.id === row.metadata.outcome);
    return (
      <Badge tone={choice?.tone}>
        {row.confirmed && <LockIcon size={11} />}
        {choice?.label ?? (row.confirmed ? '已确认' : 'Agent 记录')}
      </Badge>
    );
  }
  if (fromAgent(row)) return null;
  if (!row.confirmed)
    return <Badge tone="warn">{row.kind === 'research_report' ? '参考资料' : '待确认'}</Badge>;
  if (row.kind === 'research_report' || row.kind === 'idea_origin')
    return <Badge tone="ok">已确认</Badge>;
  return null;
}

export function BriefBody({ row }: { row: ProjectMemory }) {
  const brief = readBrief(row);
  const risk = brief.syncState !== 'clean' && brief.syncState !== 'unknown';
  return (
    <div className="space-y-5 text-[13px] leading-[1.7] [overflow-wrap:anywhere]">
      <div
        className={cn(
          'flex flex-wrap items-center gap-x-3 gap-y-1.5 text-[12px] text-[var(--sm-text-muted)]',
          risk &&
            'rounded-[var(--sm-radius-md)] bg-[var(--sm-tint-amber-bg)] px-3 py-2 text-[var(--sm-tint-amber-fg)]',
        )}
      >
        {brief.deviceLabel && <span>{brief.deviceLabel}</span>}
        {brief.branch && (
          <span className="sm-mono inline-flex min-w-0 items-center gap-1.5">
            <BranchIcon size={13} />
            {brief.branch}
          </span>
        )}
        <span className="inline-flex items-center gap-1.5">
          {risk && <AlertIcon size={14} />}
          {syncLabels[brief.syncState]}
        </span>
      </div>
      {brief.next && (
        <section className="border-l-2 border-[var(--sm-focus-ring)] pl-3.5">
          <h3 className="mb-1 text-[12px] font-semibold text-[var(--sm-tint-indigo-fg)]">下一步</h3>
          <p className="whitespace-pre-wrap text-[14px] font-medium">{brief.next}</p>
        </section>
      )}
      {briefFields.map(
        ({ key, label }) =>
          key !== 'next' &&
          brief[key] && (
            <section key={key}>
              <h3 className="mb-1 text-[12px] font-medium text-[var(--sm-text-muted)]">
                {key === 'summary' && typeof row.metadata.summary !== 'string' && !fromAgent(row)
                  ? '交接内容'
                  : label}
              </h3>
              <p className="whitespace-pre-wrap">{brief[key]}</p>
            </section>
          ),
      )}
    </div>
  );
}

export function MemoryRows({
  rows,
  onOpen,
  mixed,
}: {
  rows: ProjectMemory[];
  onOpen: (id: string) => void;
  mixed?: boolean;
}) {
  return (
    <ul className="min-w-0 divide-y divide-[var(--sm-hairline)]">
      {rows.map((row) => {
        const Icon = row.kind === 'handoff' ? ClockIcon : FileTextIcon;
        return (
          <li key={row.id}>
            <button
              type="button"
              onClick={() => onOpen(row.id)}
              className="group flex w-full cursor-pointer items-start gap-3 rounded-[var(--sm-radius-md)] px-2 py-3.5 text-left hover:bg-[var(--sm-bg-hover)]"
            >
              <Icon size={15} className="mt-0.5 shrink-0 text-[var(--sm-text-muted)]" />
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  {mixed && (
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      {labels[row.kind]}
                    </span>
                  )}
                  <span className="max-w-full truncate text-[13.5px] font-medium">
                    {memoryTitle(row)}
                  </span>
                  <State row={row} />
                  <div className="sm:ml-auto">
                    <MemoryByline row={row} />
                  </div>
                </div>
                <p className="line-clamp-2 text-[12.5px] leading-relaxed text-[var(--sm-text-muted)] [overflow-wrap:anywhere]">
                  {memoryPreview(row)}
                </p>
              </div>
              <ChevronIcon
                direction="right"
                size={13}
                className="mt-1 shrink-0 text-[var(--sm-text-muted)]"
              />
            </button>
          </li>
        );
      })}
    </ul>
  );
}

export function MemoryDetail({ row, onClose }: { row: ProjectMemory; onClose: () => void }) {
  return (
    <Drawer open title={labels[row.kind]} className="[--sm-drawer-w:660px]" onClose={onClose}>
      <div className="space-y-2">
        <h2 className="text-[19px] font-semibold [overflow-wrap:anywhere]">{memoryTitle(row)}</h2>
        <div className="flex flex-wrap items-center gap-3">
          <MemoryByline row={row} />
          <State row={row} />
        </div>
      </div>
      {row.kind === 'handoff' ? (
        <BriefBody row={row} />
      ) : (
        <ProjectMarkdown value={row.kind === 'decision' ? memoryPreview(row) : row.content} />
      )}
      {row.kind === 'idea_origin' && row.sourceId && (
        <Link
          to="/ideas"
          search={{ selectedId: row.sourceId }}
          className="self-start text-[12.5px] text-[var(--sm-tint-indigo-fg)] hover:underline"
        >
          查看原始想法
        </Link>
      )}
      {((row.kind === 'handoff' && fromAgent(row)) || row.kind === 'research_report') && (
        <p className="sm-mono border-t border-[var(--sm-hairline)] pt-3 text-[11px] text-[var(--sm-text-muted)] [overflow-wrap:anywhere]">
          来源 · {String(row.metadata.reportId || row.sourceId)}
        </p>
      )}
    </Drawer>
  );
}
