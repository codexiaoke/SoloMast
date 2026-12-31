import type { TopologyEdge, TopologyNode } from '@solomast/api-client';
import { useId, useLayoutEffect, useRef, useState } from 'react';
import {
  BranchIcon,
  FolderIcon,
  GlobeIcon,
  LayersIcon,
  ServerIcon,
  ShieldIcon,
  TerminalIcon,
} from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { cn } from '../../../../../shared/lib/cn';
import { cardHeight, cardWidth, connector, layout, visibleNodes } from './layout';
import { kinds, optional, relations, states, tone } from './model';

const icons: Record<string, typeof ServerIcon> = {
  device: ServerIcon,
  project: FolderIcon,
  site: GlobeIcon,
  domain: GlobeIcon,
  gateway: BranchIcon,
  tunnel: BranchIcon,
  certificate: ShieldIcon,
  runtime: TerminalIcon,
};
export function ResourceName({ node }: { node: TopologyNode }) {
  const Icon = icons[node.kind] ?? LayersIcon;
  return (
    <span className="flex min-w-0 max-w-full items-center gap-2">
      <Icon size={15} className="shrink-0 text-[var(--sm-text-muted)]" />
      <span className="truncate font-medium" title={node.label}>
        {node.label}
      </span>
    </span>
  );
}

export function TopologyGraph({
  nodes,
  edges,
  focus,
  select,
}: {
  nodes: TopologyNode[];
  edges: TopologyEdge[];
  focus?: string;
  select: (id: string) => void;
}) {
  const [percent, setPercent] = useState(100);
  const zoom = percent / 100;
  const [hover, setHover] = useState('');
  const ref = useRef<HTMLDivElement>(null);
  const marker = useId();
  const visible = visibleNodes(nodes, edges, focus);
  const ids = new Map(visible.map((n) => [n.id, n]));
  const links = edges.filter((e) => ids.has(e.consumerId) && ids.has(e.providerId));
  const { positions, width, height } = layout(visible, links);
  const point = focus ? positions.get(focus) : undefined;
  const { x, y } = point ?? {};
  // Keep the selected card in the viewport after direct navigation, re-layout or zoom.
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.scrollLeft = x === undefined ? 0 : (x + cardWidth / 2) * zoom - el.clientWidth / 2;
    el.scrollTop = y === undefined ? 0 : (y + cardHeight / 2) * zoom - el.clientHeight / 2;
  }, [x, y, zoom]);
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] px-3 py-2 text-[11.5px] text-[var(--sm-text-muted)]">
        <div className="flex flex-wrap items-center gap-3">
          <span>使用方 → 提供方</span>
          <span className="inline-flex items-center gap-1.5">
            <span className="w-5 border-t border-dashed" />
            可选依赖或普通关联
          </span>
        </div>
        <div className="flex items-center">
          <Button
            variant="ghost"
            size="sm"
            aria-label="缩小"
            disabled={percent <= 60}
            onClick={() => setPercent(percent - 20)}
          >
            −
          </Button>
          <Button variant="ghost" size="sm" aria-label="重置缩放" onClick={() => setPercent(100)}>
            {percent}%
          </Button>
          <Button
            variant="ghost"
            size="sm"
            aria-label="放大"
            disabled={percent >= 140}
            onClick={() => setPercent(percent + 20)}
          >
            +
          </Button>
        </div>
      </div>
      <div
        ref={ref}
        className="max-h-[56vh] min-h-[300px] overflow-auto bg-[var(--sm-bg-well)]"
        style={{
          backgroundImage: 'radial-gradient(var(--sm-hairline-strong) 0.8px, transparent 0.8px)',
          backgroundSize: '16px 16px',
        }}
      >
        <div
          className="mx-auto flex min-h-[300px] items-center overflow-hidden"
          style={{ width: width * zoom, height: height * zoom }}
        >
          <div
            className="relative shrink-0 origin-left"
            style={{ width, height, transform: `scale(${zoom})` }}
          >
            <svg width={width} height={height} aria-label="资源依赖关系" role="img">
              <title>资源依赖关系</title>
              <defs>
                <marker
                  id={marker}
                  orient="auto"
                  markerWidth="6"
                  markerHeight="6"
                  refX="6"
                  refY="3"
                >
                  <path d="M0 0L6 3L0 6Z" fill="var(--sm-chart-indigo)" />
                </marker>
              </defs>
              {links.map((e) => {
                const a = positions.get(e.consumerId),
                  b = positions.get(e.providerId);
                if (!a || !b) return null;
                const hot = hover || focus;
                const direct = hot === e.consumerId || hot === e.providerId;
                return (
                  <path
                    key={e.manualId || e.consumerId + e.relation + e.providerId}
                    d={connector(a, b)}
                    stroke="var(--sm-chart-indigo)"
                    fill="none"
                    strokeWidth={direct ? 2 : 1.35}
                    opacity={hover && !direct ? 0.15 : direct ? 1 : 0.64}
                    strokeDasharray={optional(e) ? '5 4' : undefined}
                    markerEnd={`url(#${marker})`}
                  >
                    <title>
                      {ids.get(e.consumerId)?.label} · {relations[e.relation]} ·{' '}
                      {ids.get(e.providerId)?.label}
                    </title>
                  </path>
                );
              })}
            </svg>
            {visible.map((n) => {
              const p = positions.get(n.id);
              if (!p) return null;
              return (
                <button
                  key={n.id}
                  type="button"
                  aria-pressed={n.id === focus}
                  onClick={() => select(n.id)}
                  onMouseEnter={() => setHover(n.id)}
                  onMouseLeave={() => setHover('')}
                  onFocus={() => setHover(n.id)}
                  onBlur={() => setHover('')}
                  style={{ left: p.x, top: p.y, width: cardWidth, height: cardHeight }}
                  className={cn(
                    'sm-pressable absolute flex cursor-pointer flex-col justify-center gap-1 rounded-[var(--sm-radius-lg)] border px-3 text-left text-[13px] shadow-[var(--sm-module-shadow)]',
                    n.id === focus
                      ? 'border-[var(--sm-chart-indigo)] bg-[var(--sm-bg-selected)] ring-2 ring-[var(--sm-tint-indigo-border)]'
                      : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] hover:border-[var(--sm-chart-indigo)]',
                  )}
                >
                  <ResourceName node={n} />
                  <span className="flex items-center gap-1.5 text-[11px] text-[var(--sm-text-muted)]">
                    {kinds[n.kind]}
                    <StatusDot tone={tone(n.state)} />
                    {states[n.state] ?? '待核实'}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      </div>
      {visible.length < nodes.length && (
        <p className="p-3 text-xs text-[var(--sm-text-muted)]">
          图中优先展示相邻的 {visible.length} 项。切换到列表或缩小筛选范围可查看其余资源。
        </p>
      )}
    </>
  );
}
