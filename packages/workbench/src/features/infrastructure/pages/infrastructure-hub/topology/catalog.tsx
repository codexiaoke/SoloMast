import type { TopologyNode, TopologySnapshot } from '@solomast/api-client';
import { useState } from 'react';
import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import {
  EmptyState,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { field, muted } from '../apps/store';
import { ResourceName, TopologyGraph } from './graph';
import { kinds, matches, neighborhood, states, tone } from './model';

const options = (all: string, values: string[], labels?: Record<string, string>) => [
  { id: '', label: all },
  ...Array.from(new Set(values.filter(Boolean))).map((id) => ({ id, label: labels?.[id] ?? id })),
];
export function Catalog({
  data,
  selected,
  select,
}: {
  data: TopologySnapshot;
  selected?: TopologyNode;
  select: (id?: string) => void;
}) {
  const [kind, setKind] = useState('');
  const [state, setState] = useState('');
  const [env, setEnv] = useState('');
  const [query, setQuery] = useState('');
  const [view, setView] = useState<'graph' | 'list'>('graph');
  const scope = selected ? neighborhood(data, selected.id) : data.nodes;
  const filtered = scope.filter(
    (n) => matches(n, query, kind, state, env) && n.id !== selected?.id,
  );
  const rows = selected ? [selected, ...filtered] : filtered;
  const hasFilters = !!(query || kind || state || env);
  const clear = () => {
    setKind('');
    setState('');
    setEnv('');
    setQuery('');
  };
  const byEnvironment = options(
    '全部环境',
    scope.map((n) => n.environment),
  );
  return (
    <SurfaceCard className="min-w-0 overflow-hidden" padded={false}>
      <div className="flex flex-wrap items-center justify-between gap-2 p-3">
        <div className="flex flex-wrap items-center gap-2 text-[13px]">
          {selected ? (
            <Button variant="secondary" onClick={() => select()}>
              ← 全部资源
            </Button>
          ) : (
            <strong>全部资源</strong>
          )}
          <span className={muted}>
            {rows.length} / {scope.length} 项
          </span>
        </div>
        <SegmentedControl
          ariaLabel="显示方式"
          value={view}
          onChange={setView}
          options={[
            { id: 'graph', label: '关系图' },
            { id: 'list', label: '资源列表' },
          ]}
        />
      </div>
      <div className="flex flex-wrap items-center gap-2 border-b border-[var(--sm-hairline)] px-3 pb-3">
        <div className="relative min-w-36 flex-1">
          <SearchIcon className="absolute top-2 left-2 text-[var(--sm-text-muted)]" />
          <input
            type="search"
            className={`${field} h-8 pl-8`}
            placeholder="搜索名称或编号"
            aria-label="搜索资源"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <PopoverSelect
          ariaLabel="资源类型"
          value={kind}
          options={options(
            '全部类型',
            scope.map((n) => n.kind),
            kinds,
          )}
          onChange={setKind}
        />
        <PopoverSelect
          ariaLabel="资源状态"
          value={state}
          options={options(
            '全部状态',
            scope.map((n) => n.state),
            states,
          )}
          onChange={setState}
        />
        {byEnvironment.length > 1 && (
          <PopoverSelect ariaLabel="环境" value={env} options={byEnvironment} onChange={setEnv} />
        )}
        {hasFilters && (
          <Button variant="ghost" onClick={clear}>
            重置
          </Button>
        )}
      </div>
      {!rows.length ? (
        <EmptyState title="没有匹配的资源" description="试试其他名称或筛选条件。" />
      ) : view === 'graph' ? (
        <TopologyGraph focus={selected?.id} nodes={rows} edges={data.edges} select={select} />
      ) : (
        <div className="max-h-[60vh] divide-y divide-[var(--sm-hairline)] overflow-auto">
          {rows.map((n) => (
            <button
              key={n.id}
              type="button"
              aria-pressed={selected?.id === n.id}
              onClick={() => select(n.id)}
              className="flex w-full cursor-pointer items-center gap-3 px-4 py-3 text-left text-[13px] hover:bg-[var(--sm-bg-hover)] aria-pressed:bg-[var(--sm-bg-selected)]"
            >
              <span className="min-w-0 flex-1">
                <ResourceName node={n} />
                <span className={muted}>
                  {[
                    kinds[n.kind],
                    n.environment,
                    n.manual ? '手动登记' : '',
                    n.pending ? '配置待生效' : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
              </span>
              <span className="hidden text-xs text-[var(--sm-text-muted)] sm:block">
                {n.updatedAt && new Date(n.updatedAt).toLocaleString()}
              </span>
              <Badge tone={tone(n.state)}>{states[n.state] ?? '待核实'}</Badge>
            </button>
          ))}
        </div>
      )}
      {selected && hasFilters && (
        <p className="p-3 text-xs text-[var(--sm-text-muted)]">
          筛选保留当前资源。影响分析仍包含全部已知关系。
        </p>
      )}
    </SurfaceCard>
  );
}
