import type { TopologyNode, TopologySnapshot } from '@solomast/api-client';
import { useState } from 'react';
import { muted } from '../apps/store';
import { ResourceName } from './graph';
import { kinds, tracePaths } from './model';

interface Props {
  data: TopologySnapshot;
  index: Map<string, TopologyNode>;
  focus: string;
  view: 'dependents' | 'dependencies';
  select: (id: string) => void;
}
export function ImpactList({ data, index, focus, view, select }: Props) {
  const [expanded, setExpanded] = useState('');
  const paths = tracePaths(focus, data.edges, view === 'dependents');
  return data[view].map((key) => {
    const peer = index.get(key);
    if (!peer) return null;
    const open = expanded === key;
    const { routes, branched, limited } = paths(key, open);
    const first = routes[0];
    if (!first) return null;
    const long = first.length > 6;
    return (
      <div key={key} className="space-y-1 py-2.5">
        <button
          type="button"
          className="flex w-full cursor-pointer items-center justify-between gap-2 text-left hover:underline"
          onClick={() => select(key)}
        >
          <ResourceName node={peer} />
          <span className={`shrink-0 ${muted}`}>
            {kinds[peer.kind]} · {first.length > 2 ? '间接' : '直接'}
          </span>
        </button>
        {routes.map((route) => (
          <p key={route.join('/')} className={`break-words ${muted}`}>
            {(!open && long ? [...route.slice(0, 1), '', ...route.slice(-1)] : route)
              .map((id) => index.get(id)?.label ?? '…')
              .join(' → ')}
          </p>
        ))}
        {limited && <p className={muted}>路径较多，仅展示部分结果。</p>}
        {open && !limited && branched && routes.length === 1 && (
          <p className={muted}>其余关系会绕回已访问的资源。</p>
        )}
        {(long || branched) && (
          <button
            type="button"
            className="cursor-pointer text-xs text-[var(--sm-chart-indigo)] hover:underline"
            aria-expanded={open}
            onClick={() => setExpanded(open ? '' : key)}
          >
            {open ? '收起路径' : '展开路径'}
          </button>
        )}
      </div>
    );
  });
}
