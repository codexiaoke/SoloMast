import { ChevronIcon } from '../../../../../shared/components/icons/glyphs';
import { IconButton } from '../../../../../shared/components/ui/button';
import { cn } from '../../../../../shared/lib/cn';
import type { WorkNode } from '../work-item-tree';

interface TreeIndentProps {
  node: WorkNode;
  lastChildren: Set<string>;
  expandable: boolean;
  expanded: boolean;
  onToggle: () => void;
}

export function TreeIndent({
  node,
  lastChildren,
  expandable,
  expanded,
  onToggle,
}: TreeIndentProps) {
  // Keep the nearest connectors visible even when a deep chain would crowd out the title.
  const levels: WorkNode[] = [];
  for (let child = node; child.parent && levels.length < 8; child = child.parent)
    levels.unshift(child);
  return (
    <span className="flex shrink-0 items-center self-stretch">
      {levels.map((child, index) => {
        const last = lastChildren.has(child.item.id);
        return (
          <span
            key={child.item.id}
            aria-hidden="true"
            className={cn(
              'relative w-4 self-stretch sm:w-6',
              index < levels.length - 4 && 'hidden sm:block',
            )}
          >
            {(!last || child === node) && (
              <span
                className={cn(
                  'absolute -top-3 left-3 border-l border-[var(--sm-hairline-strong)]',
                  last ? 'bottom-1/2' : '-bottom-3',
                )}
              />
            )}
            {child === node && (
              <span className="absolute left-3 top-1/2 w-2 border-t border-[var(--sm-hairline-strong)] sm:w-3" />
            )}
          </span>
        );
      })}
      {expandable ? (
        <IconButton
          size="sm"
          label={`${expanded ? '收起' : '展开'}「${node.item.title}」`}
          aria-expanded={expanded}
          onClick={onToggle}
        >
          <ChevronIcon direction={expanded ? 'down' : 'right'} />
        </IconButton>
      ) : (
        <span className="w-7" />
      )}
    </span>
  );
}
