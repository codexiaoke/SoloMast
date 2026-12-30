import type { ExternalAgent } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useProjectPlan } from '../../../../../core/project-plan';
import { useProjectSpaceConfig } from '../../../../../core/project-space-store';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import {
  priorities,
  statuses,
  WorkItemMeta,
} from '../../../../../shared/components/ui/work-item-meta';
import { ProjectMarkdown } from '../components/project-markdown';
import { WorkItemProgress } from '../components/work-item-progress';
import { pathTo, type WorkNode } from '../work-item-tree';
import { kinds } from '../work-items';
import { WorkItemActivity } from './work-item-activity';

interface Props {
  row: WorkNode;
  agents: ExternalAgent[];
  onOpen: (id: string) => void;
  onClose: () => void;
}

export function WorkItemDetail({ row, agents, onOpen, onClose }: Props) {
  const { item, fields, code, parent, children } = row;
  const projectId = item.projectId ?? '';
  const enabled = useProjectSpaceConfig(projectId).enabledModules.iterations;
  const plan = useProjectPlan(projectId);
  const iterations =
    plan.data?.iterations.filter((iteration) => iteration.workItemIds.includes(item.id)) ?? [];
  const agent = agents.find((a) => a.id === fields.agentId);
  const facts = [
    ['类型', kinds.find((k) => k.id === fields.kind)?.label],
    ['状态', statuses.find((s) => s.id === item.status)?.label],
    ['优先级', priorities.find((p) => p.id === item.priority)?.label],
    ['截止日期', item.dueDate],
    [item.details ? '最近更新的 Agent' : '关联 Agent', item.details?.agentName ?? agent?.name],
    ['关联分支', fields.branch],
    [
      '更新时间',
      new Date(item.updatedAt).toLocaleString('zh-CN', { dateStyle: 'medium', timeStyle: 'short' }),
    ],
  ];
  return (
    <Drawer open title={`${code} · 工作项详情`} onClose={onClose} className="[--sm-drawer-w:860px]">
      <div className="space-y-5">
        {parent && (
          <nav
            aria-label="上级工作项"
            className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[12px] text-[var(--sm-text-muted)]"
          >
            {pathTo(parent).map((node) => (
              <button
                key={node.item.id}
                type="button"
                className="max-w-full cursor-pointer truncate text-left hover:underline"
                onClick={() => onOpen(node.item.id)}
              >
                {node.code} · {node.item.title} ›
              </button>
            ))}
          </nav>
        )}
        <header className="space-y-2">
          <h2 className="text-[20px] font-semibold leading-snug [overflow-wrap:anywhere]">
            {item.title}
          </h2>
          {!!item.tags.length && (
            <p className="flex flex-wrap gap-2 text-[12px] text-[var(--sm-text-muted)]">
              {item.tags.map((tag) => (
                <span key={tag} className="[overflow-wrap:anywhere]">
                  #{tag}
                </span>
              ))}
            </p>
          )}
        </header>
        <div className="grid min-w-0 items-start gap-6 md:grid-cols-[minmax(0,1fr)_206px]">
          <dl className="grid grid-cols-2 gap-4 border-b border-[var(--sm-hairline)] pb-4 md:col-start-2 md:grid-cols-1 md:border-b-0 md:border-l md:pl-5">
            {facts.map(
              ([label, value]) =>
                value && (
                  <div className="min-w-0 space-y-1" key={label}>
                    <dt className="text-[12px] text-[var(--sm-text-muted)]">{label}</dt>
                    <dd className="text-[13px] [overflow-wrap:anywhere]">{value}</dd>
                  </div>
                ),
            )}
            {enabled && iterations.length > 0 && (
              <div className="min-w-0 space-y-1">
                <dt className="text-[12px] text-[var(--sm-text-muted)]">所属迭代</dt>
                {iterations.map((iteration) => (
                  <dd key={iteration.id} className="text-[13px] [overflow-wrap:anywhere]">
                    <Link
                      to="/projects/$projectId/iterations"
                      params={{ projectId }}
                      search={{ iteration: iteration.id }}
                      className="text-[var(--sm-tint-indigo-fg)] hover:underline"
                    >
                      {iteration.title}
                    </Link>
                  </dd>
                ))}
              </div>
            )}
          </dl>
          <div className="min-w-0 space-y-6 md:col-start-1 md:row-start-1">
            {item.description && <ProjectMarkdown value={item.description} />}
            {fields.criteria && (
              <section className="space-y-2">
                <h3 className="text-[13px] font-semibold">验收标准</h3>
                <ProjectMarkdown value={fields.criteria} />
              </section>
            )}
            {!!children.length && (
              <section>
                <h3 className="mb-2 flex items-center gap-3 text-[13px] font-semibold">
                  子工作项 <WorkItemProgress node={row} />
                </h3>
                <div className="divide-y divide-[var(--sm-hairline)]">
                  {children.map((child) => (
                    <div key={child.item.id} className="flex flex-wrap items-center gap-2 py-2.5">
                      <button
                        type="button"
                        className="min-w-0 flex-1 basis-36 cursor-pointer text-left text-[13px] [overflow-wrap:anywhere] hover:underline"
                        onClick={() => onOpen(child.item.id)}
                      >
                        <span className="sm-mono mr-2 text-[11px] text-[var(--sm-text-muted)]">
                          {child.code}
                        </span>
                        {child.item.title}
                      </button>
                      <WorkItemMeta item={child.item} />
                    </div>
                  ))}
                </div>
              </section>
            )}
            <WorkItemActivity row={row} />
          </div>
        </div>
      </div>
    </Drawer>
  );
}
