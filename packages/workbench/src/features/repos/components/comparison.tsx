import type { GitCommit, GitCommitPage, GitComparison } from '@solomast/api-client';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { ComboboxInput } from '../../../shared/components/ui/combobox-input';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { parseComparison, target } from '../navigation';
import { CommitLink } from './commit-summary';
import { Pending } from './common';
import { Diff } from './diff';
import { useRefs } from './ref-picker';
import { useRepo } from './repository';

export function ComparisonForm() {
  const { scope, repo, refName, search } = useRepo();
  const { options } = useRefs();
  const navigate = useNavigate();
  const initial = parseComparison(search.compare ?? '');
  const [base, setBase] = useState(initial?.base ?? repo.defaultBranch);
  const [head, setHead] = useState(initial?.head ?? refName);
  const [dots, setDots] = useState(initial?.mode === 'two-dot' ? '..' : '...');
  const suggestions = options.map((o) => o.value);
  return (
    <form
      className="repo-bar"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void navigate(
          target(scope, 'commits', { compare: base.trim() + dots + head.trim(), ref: refName }),
        );
      }}
    >
      <span className="repo-sub">基准</span>
      <ComboboxInput
        ariaLabel="基准版本"
        maxLength={255}
        placeholder="基准分支或提交"
        value={base}
        onChange={setBase}
        suggestions={suggestions}
        className="min-w-36 flex-1"
      />
      <PopoverSelect
        ariaLabel="对比方式"
        value={dots}
        onChange={setDots}
        options={[
          { id: '...', label: '三点 ...', description: '从共同祖先开始' },
          { id: '..', label: '两点 ..', description: '直接对比两个版本' },
        ]}
      />
      <span className="repo-sub">目标</span>
      <ComboboxInput
        ariaLabel="目标版本"
        maxLength={255}
        placeholder="目标分支或提交"
        value={head}
        onChange={setHead}
        suggestions={suggestions}
        className="min-w-36 flex-1"
      />
      <Button type="submit" size="sm" variant="secondary" disabled={!base.trim() || !head.trim()}>
        对比版本
      </Button>
    </form>
  );
}

// Shared ancestors need no further traversal. A single common commit is not a safe boundary for merges.
export function compareHistory(base: string, head: string, items: GitCommit[]) {
  const graph = new Map(items.map((c) => [c.oid, c]));
  function reachable(tip: string) {
    const seen = new Set<string>(),
      queue = [tip];
    for (const oid of queue) {
      if (seen.has(oid)) continue;
      seen.add(oid);
      queue.push(...(graph.get(oid)?.parents ?? []));
    }
    return seen;
  }
  const left = reachable(base),
    right = reachable(head);
  const unique = (from: Set<string>, other: Set<string>) =>
    [...from].filter((oid) => !other.has(oid));
  const ahead = unique(right, left),
    behind = unique(left, right);
  const complete = [...ahead, ...behind].every((oid) => graph.has(oid));
  return {
    complete,
    ahead: ahead.length,
    behind: behind.length,
    commits: ahead.flatMap((oid) => graph.get(oid) ?? []),
  };
}
type Pair = { base?: GitCommitPage; head?: GitCommitPage };
function Range({ data }: { data: GitComparison }) {
  const { scope, reader } = useRepo();
  const { baseOid, headOid } = data;
  const pages = useInfiniteQuery({
    queryKey: [...reader.key, 'range', baseOid, headOid],
    meta: reader.meta,
    gcTime: scope.mode === 'public' ? 0 : undefined,
    initialPageParam: { base: '', head: '' } as { base?: string; head?: string },
    queryFn: async ({ signal, pageParam }): Promise<Pair> => {
      const load = (ref: string, cursor?: string) =>
        cursor === undefined
          ? undefined
          : reader.history({ ref, cursor: cursor || undefined, limit: 100 }, signal);
      const [base, head] = await Promise.all([
        load(baseOid, pageParam.base),
        load(headOid, pageParam.head),
      ]);
      return { base, head };
    },
    getNextPageParam: (last) =>
      last.base?.nextCursor || last.head?.nextCursor
        ? { base: last.base?.nextCursor || undefined, head: last.head?.nextCursor || undefined }
        : undefined,
  });
  if (!pages.data) return <Pending error={pages.error} />;
  const range = compareHistory(
    baseOid,
    headOid,
    pages.data.pages.flatMap((p) => [...(p.head?.items ?? []), ...(p.base?.items ?? [])]),
  );
  return (
    <section className="repo-card space-y-2">
      {range.complete ? (
        <>
          <h2>
            领先 {range.ahead} · 落后 {range.behind}
          </h2>
          <div className="max-h-72 space-y-2 overflow-y-auto">
            {range.commits.map((c) => (
              <CommitLink key={c.oid} scope={scope} commit={c} />
            ))}
          </div>
        </>
      ) : (
        <>
          <p className="repo-sub">历史较长，需继续加载才能确认独有提交数。</p>
          <Button
            variant="secondary"
            disabled={pages.isFetchingNextPage}
            onClick={() => void pages.fetchNextPage()}
          >
            继续统计
          </Button>
        </>
      )}
      {pages.error && <Pending error={pages.error} />}
    </section>
  );
}
export function Comparison({ value }: { value: string }) {
  const { reader } = useRepo();
  const params = parseComparison(value);
  const query = useQuery({
    ...reader.compare(params ?? { base: '', head: '' }),
    enabled: !!params,
  });
  if (!params) return <p className="repo-error">请指定基准版本和目标版本。</p>;
  if (!query.data) return <Pending error={query.error} />;
  return (
    <>
      <Range data={query.data} />
      <Diff data={query.data} oid={query.data.headOid} />
    </>
  );
}
