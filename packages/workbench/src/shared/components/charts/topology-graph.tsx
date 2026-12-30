import { useState } from 'react';

import type { TopologyEdge, TopologyNode } from '../../../core/platform-store';
import { cn } from '../../lib/cn';

const WIDTH = 820;
const HEIGHT = 365;
const NODE_W = 166;
const NODE_H = 54;

function computeConnectedSet(
  selectedId: string | null,
  edges: readonly TopologyEdge[],
): { nodes: Set<string>; downstream: Set<string> } {
  const nodes = new Set<string>();
  const downstream = new Set<string>();
  if (!selectedId) return { nodes, downstream };
  nodes.add(selectedId);

  // Breadth-first traversal downstream so selecting a host highlights all impacted projects.
  const downQueue = [selectedId];
  while (downQueue.length > 0) {
    const curr = downQueue.shift();
    if (!curr) continue;
    for (const edge of edges) {
      if (edge.from === curr && !downstream.has(edge.to)) {
        downstream.add(edge.to);
        nodes.add(edge.to);
        downQueue.push(edge.to);
      }
    }
  }

  // Also trace direct upstream dependencies when inspecting a project node.
  const upQueue = [selectedId];
  while (upQueue.length > 0) {
    const curr = upQueue.shift();
    if (!curr) continue;
    for (const edge of edges) {
      if (edge.to === curr && !nodes.has(edge.from)) {
        nodes.add(edge.from);
        upQueue.push(edge.from);
      }
    }
  }

  return { nodes, downstream };
}

export interface TopologyGraphProps {
  nodes: readonly TopologyNode[];
  edges: readonly TopologyEdge[];
  className?: string;
}

/** Interactive SVG resource dependency topology graph highlighting blast radius on node selection. */
export function TopologyGraph({ nodes, edges, className }: TopologyGraphProps) {
  const [selectedId, setSelectedId] = useState<string | null>('n_home');
  const nodeMap = new Map(nodes.map((node) => [node.id, node]));
  const { nodes: connected, downstream } = computeConnectedSet(selectedId, edges);
  const selectedNode = selectedId ? nodeMap.get(selectedId) : undefined;
  const impactedProjects = nodes.filter(
    (node) => node.kind === 'project' && downstream.has(node.id),
  );

  return (
    <div className={cn('space-y-3', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
        <div className="flex flex-wrap items-center gap-3 text-[var(--sm-text-muted)]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-emerald)]" />
            运行正常
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-amber)]" />
            已确认波动 / 告警
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-indigo)]" />
            双向依赖链路高亮
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2 rounded-[6px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1 text-[11.5px]">
          {selectedNode ? (
            <>
              <span className="font-semibold text-[var(--sm-text)]">{selectedNode.label}</span>
              <span className="text-[var(--sm-text-muted)]">
                {impactedProjects.length > 0
                  ? `停机将影响：${impactedProjects.map((p) => p.label).join('、')}`
                  : '点击任意设备、网关或项目节点双向查看影响面'}
              </span>
              <button
                type="button"
                onClick={() => setSelectedId(null)}
                className="inline-flex min-h-[24px] cursor-pointer items-center rounded bg-[var(--sm-bg-pill)] px-2 text-[10.5px] text-[var(--sm-text)] hover:bg-[var(--sm-bg-selected)]"
              >
                查看全景
              </button>
            </>
          ) : (
            <span className="text-[var(--sm-text-muted)]">
              点击任意节点可模拟停机影响面并追踪上游依赖
            </span>
          )}
        </div>
      </div>

      <div className="relative overflow-x-auto rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
        <div className="relative min-w-[720px]">
          <svg
            viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
            role="img"
            aria-label="设备、隧道、基础设施与项目依赖资源拓扑图"
            className="h-[340px] w-full"
          >
            <title>SoloMast 资源依赖拓扑图</title>
            {edges.map((edge) => {
              const src = nodeMap.get(edge.from);
              const dst = nodeMap.get(edge.to);
              if (!src || !dst) return null;
              const x1 = src.x + NODE_W / 2;
              const y1 = src.y;
              const x2 = dst.x - NODE_W / 2;
              const y2 = dst.y;
              const midX = (x1 + x2) / 2;
              const isHighlighted =
                !selectedId || (connected.has(edge.from) && connected.has(edge.to));
              const stroke = edge.degraded
                ? 'var(--sm-chart-amber)'
                : isHighlighted && selectedId
                  ? 'var(--sm-chart-indigo)'
                  : 'var(--sm-hairline-strong)';
              return (
                <path
                  key={`${edge.from}->${edge.to}`}
                  d={`M ${x1} ${y1} C ${midX} ${y1}, ${midX} ${y2}, ${x2} ${y2}`}
                  fill="none"
                  stroke={stroke}
                  strokeWidth={isHighlighted && selectedId ? 2.2 : 1.5}
                  strokeDasharray={edge.degraded ? '5 3' : undefined}
                  opacity={isHighlighted ? 1 : 0.25}
                />
              );
            })}
          </svg>

          {nodes.map((node) => {
            const active = node.id === selectedId;
            const inChain = !selectedId || connected.has(node.id);
            const leftPct = ((node.x - NODE_W / 2) / WIDTH) * 100;
            const topPct = ((node.y - NODE_H / 2) / HEIGHT) * 100;
            const widthPct = (NODE_W / WIDTH) * 100;
            const heightPct = (NODE_H / HEIGHT) * 100;

            return (
              <button
                key={node.id}
                type="button"
                aria-pressed={active}
                onClick={() => setSelectedId((prev) => (prev === node.id ? null : node.id))}
                style={{
                  left: `${leftPct}%`,
                  top: `${topPct}%`,
                  width: `${widthPct}%`,
                  height: `${heightPct}%`,
                }}
                className={cn(
                  'sm-pressable absolute flex cursor-pointer flex-col justify-center rounded-[var(--sm-radius-md)] border px-2.5 text-left transition-opacity',
                  active
                    ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-bg-selected)] shadow-[var(--sm-module-shadow)]'
                    : node.status === 'warn'
                      ? 'border-[var(--sm-tint-amber-border)] bg-[var(--sm-bg-elevated)]'
                      : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] hover:border-[var(--sm-border-hover)]',
                  !inChain && 'opacity-35',
                )}
              >
                <div className="flex items-center justify-between gap-1.5">
                  <span className="truncate text-[12px] font-semibold text-[var(--sm-text)]">
                    {node.label}
                  </span>
                  <span
                    className={cn(
                      'h-2 w-2 shrink-0 rounded-full',
                      node.status === 'ok'
                        ? 'bg-[var(--sm-chart-emerald)]'
                        : node.status === 'warn'
                          ? 'bg-[var(--sm-chart-amber)]'
                          : 'bg-[var(--sm-chart-alert)]',
                    )}
                  />
                </div>
                <span className="truncate text-[10.5px] text-[var(--sm-text-muted)]">
                  {node.sublabel}
                </span>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}
