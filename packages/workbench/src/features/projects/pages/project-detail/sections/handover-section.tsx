import type { ExternalAgent, Project, ProjectMemory } from '@solomast/api-client';
import type { UseQueryResult } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { buildProjectModulePath } from '../../../../../core/project-space-types';
import { useWorkspace } from '../../../../../core/workspace-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';
import { HandoffContext } from '../components/handoff-context';
import { BriefBody, MemoryByline, MemoryDetail, MemoryRows } from '../components/memory-record';
import { MemoryToolbar } from '../components/memory-toolbar';
import { filterMemories, type MemorySearch, type MemoryView, memoryTitle } from '../project-memory';

interface Props {
  project: Project;
  agents: ExternalAgent[];
  query: UseQueryResult<ProjectMemory[]>;
  search?: MemorySearch;
}

const empty = {
  archive: ['暂无立项与调研资料', '从想法池立项时，原始想法和调研报告会随项目保留。'],
  decision: ['暂无决策记录', 'Agent 记录的方案取舍和理由会显示在这里。'],
  note: ['暂无项目笔记', '这里汇集 Agent 留下的排查过程、关键链接和待验证的想法。'],
} as const;

export function HandoverSection({ project, agents, query, search = {} }: Props) {
  const navigate = useNavigate();
  const { user } = useWorkspace();
  const [term, setTerm] = useState('');
  const view = search.view ?? 'handoff';
  const all = query.data ?? [];
  const searching = Boolean(term.trim());
  const rows = filterMemories(all, view, term, user?.id);
  const active = all.find((row) => row.id === search.record);
  const landing = view === 'handoff' && !searching;
  const current = landing ? rows[0] : undefined;
  const to = buildProjectModulePath(project.id, 'memory');
  function switchView(next: MemoryView) {
    setTerm('');
    void navigate({ to, search: { view: next } });
  }
  function openRecord(record?: string) {
    void navigate({ to, search: { view, record }, replace: !record });
  }
  const [title, description]: readonly [string, string] = searching
    ? ['没有匹配的记忆', '试试其他关键词。']
    : view === 'handoff'
      ? ['暂无交接简报', 'Agent 提交的交接会自动出现在这里。']
      : empty[view];

  return (
    <PageShell title="记忆与交接" maxWidthClass="max-w-[1180px]">
      <MemoryToolbar view={view} term={term} setTerm={setTerm} switchView={switchView} />
      {query.isLoading ? (
        <ListRowsSkeleton rows={5} />
      ) : query.isError ? (
        <EmptyState
          title="记忆加载失败"
          description="请检查网络或项目访问权限。"
          action={
            <Button variant="secondary" onClick={() => void query.refetch()}>
              重试
            </Button>
          }
        />
      ) : (
        <div className={cn('min-w-0', landing && 'grid gap-7 lg:grid-cols-[minmax(0,1fr)_276px]')}>
          <div className="min-w-0">
            {current && (
              <article className="space-y-5 py-2">
                <header className="space-y-2">
                  <MemoryByline row={current} />
                  <h2 className="text-[20px] font-semibold tracking-tight [overflow-wrap:anywhere]">
                    {memoryTitle(current)}
                  </h2>
                </header>
                <BriefBody row={current} />
              </article>
            )}
            {landing && !current && (
              <div className="space-y-3 py-4">
                {project.summary && (
                  <>
                    <h2 className="text-[13px] font-medium text-[var(--sm-text-muted)]">
                      项目目标
                    </h2>
                    <p className="whitespace-pre-wrap text-[15px] leading-relaxed [overflow-wrap:anywhere]">
                      {project.summary}
                    </p>
                  </>
                )}
                <div className="py-6">
                  <h2 className="text-[15px] font-medium">{title}</h2>
                  <p className="mt-1 text-[13px] text-[var(--sm-text-muted)]">{description}</p>
                </div>
              </div>
            )}
            {landing && rows.length > 1 && (
              <h2 className="mt-7 border-t border-[var(--sm-hairline)] pt-5 text-[14px] font-semibold">
                历史交接{' '}
                <span className="ml-1 text-[12px] font-normal text-[var(--sm-text-muted)]">
                  {rows.length - 1}
                </span>
              </h2>
            )}
            {searching && (
              <p className="mb-2 text-[12px] text-[var(--sm-text-muted)]">
                全部记忆 · {rows.length} 条结果
              </p>
            )}
            {!landing && !rows.length ? (
              <EmptyState
                title={title}
                description={description}
                action={
                  searching ? (
                    <Button variant="secondary" onClick={() => setTerm('')}>
                      清除搜索
                    </Button>
                  ) : undefined
                }
              />
            ) : (
              <MemoryRows
                rows={landing ? rows.slice(1) : rows}
                mixed={searching}
                onOpen={openRecord}
              />
            )}
          </div>
          {landing && (
            <HandoffContext
              project={project}
              agents={agents}
              latest={current}
              memories={all}
              onOpen={openRecord}
            />
          )}
        </div>
      )}
      {active && <MemoryDetail row={active} onClose={() => openRecord()} />}
    </PageShell>
  );
}
