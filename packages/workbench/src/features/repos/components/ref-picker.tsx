import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { BranchIcon, ChevronIcon } from '../../../shared/components/icons/glyphs';
import { Button } from '../../../shared/components/ui/button';
import { type RepoTab, target } from '../navigation';
import { useRepo } from './repository';

export function useRefs() {
  const { reader } = useRepo();
  const branches = useQuery(reader.branches());
  const tags = useQuery(reader.tags());
  const options = [
    ...(branches.data?.items ?? []).map((b) => ({ name: b.name, value: b.name, type: '分支' })),
    ...(tags.data?.items ?? []).map((t) => ({
      name: t.name,
      value: `refs/tags/${t.name}`,
      type: '标签',
    })),
  ];
  return { branches, tags, options };
}
export function RefPicker({ tab }: { tab: RepoTab }) {
  const { scope, refName, search } = useRepo();
  const navigate = useNavigate();
  const { options, branches, tags } = useRefs();
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  function choose(ref: string) {
    setOpen(false);
    setQ('');
    void navigate(
      target(scope, tab, {
        ...search,
        ref,
        line: undefined,
        commit: undefined,
        compare: undefined,
      }),
    );
  }
  const matches = options.filter((o) => o.name.toLowerCase().includes(q.toLowerCase()));
  return (
    <fieldset
      className="relative min-w-0 max-w-full"
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false);
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false);
      }}
    >
      <Button
        variant="secondary"
        aria-expanded={open}
        className="max-w-full"
        onClick={() => setOpen(!open)}
      >
        <BranchIcon size={14} />
        <span className="sm-mono max-w-44 truncate">{refName}</span>
        <ChevronIcon direction="down" size={12} />
      </Button>
      {open && (
        <div className="repo-card absolute top-full left-0 z-20 mt-1 w-[min(280px,80vw)] bg-[var(--sm-bg-elevated)] p-2 shadow-[var(--sm-shadow-dialog)]">
          <input
            className="repo-field mb-2 w-full"
            value={q}
            aria-label="搜索分支或标签"
            placeholder="搜索分支或标签"
            onChange={(e) => setQ(e.target.value)}
            onKeyDown={(e) => {
              if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
              e.preventDefault();
              if (matches[0]) choose(matches[0].value);
            }}
          />
          <div className="max-h-60 overflow-y-auto">
            {matches.map((o) => (
              <button
                type="button"
                className="flex w-full cursor-pointer gap-2 rounded-md p-2 text-left hover:bg-[var(--sm-bg-hover)]"
                key={o.value}
                onClick={() => choose(o.value)}
              >
                <span className="repo-sub shrink-0">{o.type}</span>
                <span className="sm-mono">{o.name}</span>
              </button>
            ))}
            {!matches.length && (
              <p className="repo-sub">
                {branches.isPending || tags.isPending ? '加载中…' : '没有匹配的分支或标签'}
              </p>
            )}
          </div>
        </div>
      )}
    </fieldset>
  );
}
