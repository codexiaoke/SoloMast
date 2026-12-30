import { cn } from '../../../../../shared/lib/cn';
import type { WorkNode } from '../work-item-tree';

export function WorkItemProgress({ node }: { node: WorkNode }) {
  if (!node.children.length) return null;
  const { done, total } = node;
  if (!total) return <span className="text-[11px] text-[var(--sm-text-muted)]">下级已取消</span>;
  const label = `末级工作项已完成 ${done}/${total}，不计已取消项`;
  return (
    <span
      title={label}
      className="sm-mono inline-flex items-center gap-1.5 text-[11px] text-[var(--sm-text-muted)]"
    >
      <span
        role="progressbar"
        aria-label={label}
        aria-valuenow={done}
        aria-valuemin={0}
        aria-valuemax={total}
        className="h-1 w-10 overflow-hidden rounded-full bg-[var(--sm-hairline-strong)]"
      >
        <span
          className={cn(
            'block h-full rounded-full',
            done === total ? 'bg-[var(--sm-tint-emerald-fg)]' : 'bg-[var(--sm-tint-indigo-fg)]',
          )}
          style={{ width: `${(done / total) * 100}%` }}
        />
      </span>
      {done}/{total}
    </span>
  );
}
