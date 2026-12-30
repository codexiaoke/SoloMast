import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { cn } from '../../../../../shared/lib/cn';
import { type MemoryView, views } from '../project-memory';

interface ToolbarProps {
  view: MemoryView;
  term: string;
  setTerm: (text: string) => void;
  switchView: (view: MemoryView) => void;
}

export function MemoryToolbar({ view, term, setTerm, switchView }: ToolbarProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <nav aria-label="记忆分类" className="flex max-w-full flex-wrap items-center gap-x-5 gap-y-1">
        {views.map(({ id, label }) => {
          const selected = view === id && !term.trim();
          return (
            <button
              type="button"
              key={id}
              onClick={() => switchView(id)}
              aria-pressed={selected}
              className={cn(
                'cursor-pointer border-b-2 py-2 text-[13px] font-medium transition-colors',
                selected
                  ? 'border-[var(--sm-focus-ring)] text-[var(--sm-text)]'
                  : 'border-transparent text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
              )}
            >
              {label}
            </button>
          );
        })}
      </nav>
      <label className="sm-input-shell flex h-[30px] w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2 text-[var(--sm-text-muted)] sm:w-56">
        <SearchIcon size={14} />
        <input
          aria-label="搜索全部记忆"
          type="search"
          value={term}
          onChange={(e) => setTerm(e.target.value)}
          placeholder="搜索全部记忆"
          className="min-w-0 flex-1 text-[12px] text-[var(--sm-text)]"
        />
      </label>
    </div>
  );
}
