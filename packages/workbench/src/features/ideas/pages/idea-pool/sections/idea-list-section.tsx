import type { IdeaCategory } from '@solomast/api-client';

import { SearchIcon, StarIcon } from '../../../../../shared/components/icons/glyphs';
import { type SemanticTone, StatusDot } from '../../../../../shared/components/ui/badge';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { cn } from '../../../../../shared/lib/cn';
import type { IdeaViewItem } from '../../../api/use-ideas';
import type { IdeaFilterId } from '../use-idea-pool-page';

const STATUS_TONES: Record<IdeaViewItem['researchStatus'], SemanticTone> = {
  active: 'neutral',
  running: 'accent',
  converted: 'ok',
  archived: 'warn',
};

const FILTER_ITEMS: ReadonlyArray<{ id: IdeaFilterId; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'starred', label: '重点' },
  { id: 'running', label: '调研中' },
  { id: 'converted', label: '已立项' },
  { id: 'active', label: '待评估' },
];

export interface IdeaListSectionProps {
  allIdeas: readonly IdeaViewItem[];
  ideas: readonly IdeaViewItem[];
  categories: readonly IdeaCategory[];
  categoryFilterId: string;
  loading: boolean;
  selectedId: string | undefined;
  filter: IdeaFilterId;
  query: string;
  onFilterChange: (next: IdeaFilterId) => void;
  onCategoryFilterChange: (next: string) => void;
  onQueryChange: (next: string) => void;
  onSelect: (ideaId: string) => void;
  onToggleStar: (idea: IdeaViewItem) => void;
}

/** Clean master list column for Idea Pool with compact search, category filter, and scannable rows. */
export function IdeaListSection({
  allIdeas,
  ideas,
  categories,
  categoryFilterId,
  loading,
  selectedId,
  filter,
  query,
  onFilterChange,
  onCategoryFilterChange,
  onQueryChange,
  onSelect,
  onToggleStar,
}: IdeaListSectionProps) {
  const categoryOptions = [
    { id: '', label: '全部分类' },
    ...categories.map((cat) => ({
      id: cat.id,
      label: `${cat.name} (${cat.ideaCount})`,
    })),
  ];

  return (
    <div className="flex flex-col">
      <div className="space-y-2.5 border-b border-[var(--sm-hairline)] p-3">
        <div className="flex items-center gap-2">
          <div className="sm-input-shell flex min-w-0 flex-1 items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5">
            <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
            <input
              type="text"
              value={query}
              onChange={(event) => onQueryChange(event.target.value)}
              placeholder="搜索想法或标签…"
              aria-label="筛选想法池"
              className="sm-bare-input h-8 w-full border-0 bg-transparent text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
          </div>

          {categories.length > 0 ? (
            <PopoverSelect
              ariaLabel="按分类筛选想法"
              compact
              align="right"
              value={categoryFilterId}
              options={categoryOptions}
              onChange={onCategoryFilterChange}
            />
          ) : null}
        </div>

        <div className="flex flex-wrap gap-1">
          {FILTER_ITEMS.map((item) => {
            const active = item.id === filter;
            return (
              <button
                key={item.id}
                type="button"
                aria-pressed={active}
                onClick={() => onFilterChange(item.id)}
                className={cn(
                  'min-h-[24px] cursor-pointer rounded-[6px] px-2 text-[11.5px] font-medium transition-colors',
                  active
                    ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                    : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                )}
              >
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      <div className="divide-y divide-[var(--sm-hairline)]">
        {loading ? (
          <ListRowsSkeleton rows={5} />
        ) : ideas.length === 0 ? (
          <p className="px-4 py-10 text-center text-[12.5px] text-[var(--sm-text-muted)]">
            {allIdeas.length === 0
              ? '还没有想法，点击右上角「+ 记录新想法」开始。'
              : '没有符合筛选条件的想法。'}
          </p>
        ) : (
          ideas.map((idea) => {
            const active = idea.id === selectedId;
            return (
              <div
                key={idea.id}
                className={cn(
                  'flex items-start gap-1.5 px-3 py-3 transition-colors',
                  active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                <button
                  type="button"
                  aria-label={idea.starred ? '取消星标' : '设为重点想法'}
                  aria-pressed={idea.starred}
                  onClick={() => onToggleStar(idea)}
                  className={cn(
                    'mt-0.5 inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-[var(--sm-bg-pill)]',
                    idea.starred ? 'text-[var(--sm-tint-amber-fg)]' : 'text-[var(--sm-text-muted)]',
                  )}
                >
                  <StarIcon size={13} filled={idea.starred} />
                </button>

                <button
                  type="button"
                  onClick={() => onSelect(idea.id)}
                  className="min-w-0 flex-1 cursor-pointer text-left"
                >
                  <p className="line-clamp-2 text-[13px] font-medium leading-[1.45] text-[var(--sm-text)]">
                    {idea.title}
                  </p>
                  <div className="mt-1.5 flex items-center gap-2 text-[11px] text-[var(--sm-text-muted)]">
                    <span className="inline-flex shrink-0 items-center gap-1.5">
                      <StatusDot
                        tone={STATUS_TONES[idea.researchStatus]}
                        pulse={idea.researchStatus === 'running'}
                      />
                      <span>{idea.researchLabel}</span>
                    </span>
                    {idea.category ? (
                      <>
                        <span className="opacity-40">·</span>
                        <span className="truncate">{idea.category}</span>
                      </>
                    ) : null}
                    <span className="sm-mono ml-auto shrink-0 opacity-75">{idea.updatedAt}</span>
                  </div>
                </button>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
