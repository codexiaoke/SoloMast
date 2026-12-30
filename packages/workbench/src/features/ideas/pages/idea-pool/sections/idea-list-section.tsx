import type { IdeaCategory } from '@solomast/api-client';

import { DistributionBar } from '../../../../../shared/components/charts/progress-charts';
import { SearchIcon, StarIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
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

/** Master column for the real PostgreSQL-backed Idea Pool with distribution bar and quick filters. */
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
  const segments = [
    {
      id: 'running',
      label: '调研中',
      count: allIdeas.filter((i) => i.researchStatus === 'running').length,
      tone: 'indigo' as const,
    },
    {
      id: 'converted',
      label: '已立项',
      count: allIdeas.filter((i) => i.researchStatus === 'converted').length,
      tone: 'emerald' as const,
    },
    {
      id: 'active',
      label: '待评估',
      count: allIdeas.filter((i) => i.researchStatus === 'active').length,
      tone: 'neutral' as const,
    },
    {
      id: 'archived',
      label: '搁置/归档',
      count: allIdeas.filter((i) => i.researchStatus === 'archived').length,
      tone: 'amber' as const,
    },
  ];

  return (
    <div className="flex flex-col">
      <div className="space-y-3 border-b border-[var(--sm-hairline)] p-3.5">
        <DistributionBar segments={segments} />

        <div className="sm-input-shell flex items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5">
          <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="搜索标题、标签或想法摘要…"
            aria-label="筛选想法池"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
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
                  'min-h-[24px] cursor-pointer rounded-[6px] px-2 text-[11px] font-medium transition-colors',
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

        {categories.length > 0 ? (
          <div className="flex flex-wrap items-center gap-1 border-t border-[var(--sm-hairline)] pt-2">
            <button
              type="button"
              aria-pressed={categoryFilterId === ''}
              onClick={() => onCategoryFilterChange('')}
              className={cn(
                'min-h-[22px] cursor-pointer rounded-[5px] px-2 text-[11px] transition-colors',
                categoryFilterId === ''
                  ? 'bg-[var(--sm-bg-pill)] font-medium text-[var(--sm-text)]'
                  : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
              )}
            >
              全部分类
            </button>
            {categories.map((cat) => {
              const active = categoryFilterId === cat.id;
              return (
                <button
                  key={cat.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => onCategoryFilterChange(active ? '' : cat.id)}
                  className={cn(
                    'min-h-[22px] cursor-pointer rounded-[5px] px-2 text-[11px] transition-colors',
                    active
                      ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                      : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                  )}
                >
                  {cat.name}
                  <span className="sm-mono ml-1 opacity-70">{cat.ideaCount}</span>
                </button>
              );
            })}
          </div>
        ) : null}
      </div>

      <div className="divide-y divide-[var(--sm-hairline)]">
        {loading ? (
          <ListRowsSkeleton rows={5} />
        ) : ideas.length === 0 ? (
          <p className="px-4 py-8 text-center text-[12px] text-[var(--sm-text-muted)]">
            {allIdeas.length === 0
              ? '还没有想法记录，点击右上角「+ 记录新想法」开始沉淀灵感。'
              : '没有符合当前条件的想法记录。'}
          </p>
        ) : (
          ideas.map((idea) => {
            const active = idea.id === selectedId;
            return (
              <div
                key={idea.id}
                className={cn(
                  'flex items-start gap-2 px-3.5 py-3 transition-colors',
                  active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                <button
                  type="button"
                  aria-label={idea.starred ? '取消星标' : '设为重点想法'}
                  aria-pressed={idea.starred}
                  onClick={() => onToggleStar(idea)}
                  className={cn(
                    'mt-0.5 inline-flex h-7 w-7 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-[var(--sm-bg-pill)]',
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
                  <p className="line-clamp-2 text-[12.5px] font-medium leading-[1.45] text-[var(--sm-text)]">
                    {idea.title}
                  </p>
                  <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
                    <Badge tone={STATUS_TONES[idea.researchStatus]}>{idea.researchLabel}</Badge>
                    {idea.category ? (
                      <span className="text-[11px] text-[var(--sm-text-muted)]">
                        {idea.category}
                      </span>
                    ) : null}
                    <span className="sm-mono ml-auto text-[10.5px] text-[var(--sm-text-muted)]">
                      {idea.updatedAt}
                    </span>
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
