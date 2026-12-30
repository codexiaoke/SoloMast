import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { priorities } from '../../../../../shared/components/ui/work-item-meta';
import { type ItemFilters, type ItemRow, kinds, sortOptions } from '../work-items';

interface FiltersProps {
  rows: ItemRow[];
  filters: ItemFilters;
  onChange: (next: ItemFilters) => void;
  canCollapse: boolean;
  hasCollapsed: boolean;
  onToggle: () => void;
}

export function WorkItemFilters({
  rows,
  filters,
  onChange,
  canCollapse,
  hasCollapsed,
  onToggle,
}: FiltersProps) {
  const tabs = [
    { id: 'all' as const, label: '全部', count: rows.length },
    ...kinds.map((k) => ({ ...k, count: rows.filter((r) => r.fields.kind === k.id).length })),
  ];
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex flex-wrap items-center gap-1">
        <SegmentedControl
          ariaLabel="工作项类型"
          options={tabs}
          value={filters.kind}
          onChange={(kind) => onChange({ ...filters, kind })}
        />
        {canCollapse && (
          <Button variant="ghost" size="sm" onClick={onToggle}>
            {hasCollapsed ? '全部展开' : '全部收起'}
          </Button>
        )}
      </div>
      <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <label className="sm-input-shell flex h-[30px] w-full items-center sm:w-auto gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2 text-[var(--sm-text-muted)]">
          <SearchIcon size={13} />
          <input
            aria-label="搜索工作项"
            type="search"
            placeholder="搜索标题、编号或分支"
            value={filters.search}
            onChange={(e) => onChange({ ...filters, search: e.target.value })}
            className="min-w-0 flex-1 sm:w-40 text-[12px] text-[var(--sm-text)]"
          />
        </label>
        <PopoverSelect
          ariaLabel="筛选优先级"
          options={[{ id: 'all', label: '全部优先级' }, ...priorities]}
          value={filters.priority}
          onChange={(priority) => onChange({ ...filters, priority })}
        />
        <PopoverSelect
          ariaLabel="排序方式"
          align="right"
          options={sortOptions}
          value={filters.sort}
          onChange={(sort) => onChange({ ...filters, sort })}
        />
      </div>
    </div>
  );
}
