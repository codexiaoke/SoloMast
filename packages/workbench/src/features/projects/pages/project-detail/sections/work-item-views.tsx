import type { ExternalAgent } from '@solomast/api-client';
import { MessageIcon } from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { statuses, WorkItemMeta } from '../../../../../shared/components/ui/work-item-meta';
import { cn } from '../../../../../shared/lib/cn';
import { TreeIndent } from '../components/tree-indent';
import { WorkItemProgress } from '../components/work-item-progress';
import type { treeView, WorkNode } from '../work-item-tree';
import { kinds } from '../work-items';

interface ViewProps {
  visible: ReturnType<typeof treeView>;
  collapsed: Set<string>;
  onToggle: (id: string) => void;
  agents: ExternalAgent[];
  view: 'list' | 'board';
  onOpen: (id: string) => void;
}

export function WorkItemViews({ visible, collapsed, onToggle, view, agents, onOpen }: ViewProps) {
  const board = view === 'board';

  function renderRow(row: WorkNode) {
    const { item, code, fields, parent } = row;
    const matched = visible.matches.has(item.id);
    const expanded = !collapsed.has(item.id);
    const done = item.status === 'done';
    const kind = kinds.find((k) => k.id === fields.kind);
    const agent = item.details?.agentName ?? agents.find((a) => a.id === fields.agentId)?.name;
    return (
      <div
        key={item.id}
        className={cn(
          'flex min-w-0 gap-2 text-[12px]',
          board
            ? 'flex-col rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)] p-3 shadow-sm'
            : 'flex-wrap items-center px-1 py-2.5 hover:bg-[var(--sm-bg-hover)]',
          !matched && 'bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
        )}
      >
        {board && parent && (
          <button
            type="button"
            className="truncate text-left text-[11px] text-[var(--sm-text-muted)] hover:underline"
            onClick={() => onOpen(parent.item.id)}
          >
            ↳ {parent.code} {parent.item.title}
          </button>
        )}
        {!board && (
          <TreeIndent
            node={row}
            lastChildren={visible.lastChildren}
            expandable={visible.branches.has(item.id)}
            expanded={expanded}
            onToggle={() => onToggle(item.id)}
          />
        )}
        <div className={board ? 'contents' : 'flex min-w-0 flex-1 basis-48 items-center gap-1'}>
          <button
            type="button"
            onClick={() => onOpen(item.id)}
            className={cn(
              'flex min-w-0 cursor-pointer gap-2 text-left',
              board ? 'flex-col' : 'flex-col gap-0.5 sm:flex-row sm:items-center sm:gap-2',
            )}
          >
            <span className="flex w-[112px] shrink-0 items-center gap-2 text-[11.5px]">
              <span className="sm-mono text-[var(--sm-text-muted)]">{code}</span>
              <span className="flex items-center gap-1 text-[var(--sm-text-muted)]">
                {kind && kind.id !== 'task' && <StatusDot tone={kind.tone} />}
                {kind?.label}
              </span>
            </span>
            <span
              className={cn(
                'text-[13px] font-medium [overflow-wrap:anywhere]',
                !board && 'line-clamp-2 sm:block sm:truncate',
                done && 'text-[var(--sm-text-muted)] line-through',
              )}
            >
              {item.title}
            </span>
          </button>
        </div>
        {(agent || fields.comments.length > 0 || row.children.length > 0) && (
          <div className="flex items-center gap-2 text-[11px] text-[var(--sm-text-muted)]">
            {agent && <span className="max-w-28 truncate">{agent}</span>}
            <WorkItemProgress node={row} />
            {fields.comments.length > 0 && (
              <span className="inline-flex items-center gap-1">
                <MessageIcon size={12} />
                {fields.comments.length}
              </span>
            )}
          </div>
        )}
        {matched && <WorkItemMeta item={item} board={board} />}
      </div>
    );
  }
  const list = 'divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]';
  if (!board) return <div className={list}>{visible.list.map(renderRow)}</div>;
  return (
    <div className="flex snap-x items-stretch gap-3 overflow-x-auto pb-4">
      {statuses.map(({ id, label, tone }) => {
        const column = visible.board.filter((r) => r.item.status === id);
        if (!column.length && (id === 'inbox' || id === 'canceled')) return null;
        return (
          <section
            key={id}
            aria-label={label}
            className="min-h-52 min-w-[236px] flex-1 snap-start space-y-2 rounded-[var(--sm-radius-lg)] bg-[var(--sm-bg-well)] p-2"
          >
            <h2 className="flex items-center gap-2 px-1 py-1 text-[12px] font-semibold">
              <StatusDot tone={tone ?? 'neutral'} />
              {label}
              <span className="sm-mono font-normal text-[var(--sm-text-muted)]">
                {column.length}
              </span>
            </h2>
            {column.map(renderRow)}
            {!column.length && (
              <p className="py-5 text-center text-[12px] text-[var(--sm-text-muted)]">暂无工作项</p>
            )}
          </section>
        );
      })}
    </div>
  );
}
