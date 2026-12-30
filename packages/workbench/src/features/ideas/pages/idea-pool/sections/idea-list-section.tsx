import type { IdeaRecord } from '../../../../../core/workbench-store';
import { DistributionBar } from '../../../../../shared/components/charts/progress-charts';
import { SearchIcon, StarIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { cn } from '../../../../../shared/lib/cn';
import type { IdeaFilterId } from '../use-idea-pool-page';

const STATUS_TONES: Record<IdeaRecord['researchStatus'], SemanticTone> = {
  reported: 'ok',
  running: 'accent',
  none: 'neutral',
  converted: 'warn',
  archived: 'neutral',
};

const FILTER_ITEMS: ReadonlyArray<{ id: IdeaFilterId; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'starred', label: '重点' },
  { id: 'reported', label: '已出报告' },
  { id: 'running', label: '调研中' },
  { id: 'none', label: '未调研' },
];

export interface IdeaListSectionProps {
  allIdeas: readonly IdeaRecord[];
  ideas: readonly IdeaRecord[];
  selectedId: string | undefined;
  filter: IdeaFilterId;
  query: string;
  onFilterChange: (next: IdeaFilterId) => void;
  onQueryChange: (next: string) => void;
  onSelect: (ideaId: string) => void;
  onToggleStar: (ideaId: string) => void;
}

/** Master column for the Idea Pool combining research distribution breakdown and quick triage list. */
export function IdeaListSection({
  allIdeas,
  ideas,
  selectedId,
  filter,
  query,
  onFilterChange,
  onQueryChange,
  onSelect,
  onToggleStar,
}: IdeaListSectionProps) {
  const segments = [
    {
      id: 'reported',
      label: '已出报告',
      count: allIdeas.filter((i) => i.researchStatus === 'reported').length,
      tone: 'emerald' as const,
    },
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
      tone: 'amber' as const,
    },
    {
      id: 'none',
      label: '待评估',
      count: allIdeas.filter((i) => i.researchStatus === 'none' || i.researchStatus === 'archived')
        .length,
      tone: 'neutral' as const,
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
      </div>

      <div className="divide-y divide-[var(--sm-hairline)]">
        {ideas.length === 0 ? (
          <p className="px-4 py-8 text-center text-[12px] text-[var(--sm-text-muted)]">
            没有符合当前条件的想法记录。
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
                  onClick={() => onToggleStar(idea.id)}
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
                    <span className="text-[11px] text-[var(--sm-text-muted)]">{idea.category}</span>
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
