import type { TopologyEdge, TopologyNode } from '@solomast/api-client';

export const cardWidth = 176;
export const cardHeight = 60;
const column = cardWidth + 58;
const row = cardHeight + 30;
const pad = 32;
interface Point {
  x: number;
  y: number;
}

// A simple alphabetical cut can hide every provider of a selected resource.
// Fill the canvas with its closest neighbors before moving to other components.
export function visibleNodes(nodes: TopologyNode[], edges: TopologyEdge[], focus?: string) {
  const limit = 48;
  if (nodes.length <= limit) return nodes;
  const index = new Map(nodes.map((node) => [node.id, node]));
  const neighbors = new Map(nodes.map((node) => [node.id, new Set<string>()]));
  for (const edge of edges) {
    const a = neighbors.get(edge.consumerId);
    const b = neighbors.get(edge.providerId);
    if (!a || !b) continue;
    a.add(edge.providerId);
    b.add(edge.consumerId);
  }
  const starts = [...neighbors].sort((a, b) => b[1].size - a[1].size).map(([id]) => id);
  if (focus) starts.unshift(focus);
  const visible: TopologyNode[] = [];
  for (const id of starts) {
    if (!index.has(id)) continue;
    const component = new Set([id]);
    for (const next of component) {
      const node = index.get(next);
      if (!node) continue;
      visible.push(node);
      if (visible.length === limit) return visible;
      index.delete(next);
      for (const peer of neighbors.get(next) ?? []) component.add(peer);
    }
  }
  return visible;
}

// Place consumers before providers. Breaking a cycle only affects placement, never the edges.
export function layout(nodes: TopologyNode[], edges: TopologyEdge[]) {
  const pending = new Set(nodes.map((n) => n.id));
  const linked = new Set(edges.flatMap((e) => [e.consumerId, e.providerId]));
  const loose = nodes.filter((n) => !linked.has(n.id));
  for (const n of loose) pending.delete(n.id);
  const columns: string[][] = [];
  while (pending.size) {
    const incoming = new Set(
      edges.filter((e) => pending.has(e.consumerId)).map((e) => e.providerId),
    );
    const roots = Array.from(pending).filter((id) => !incoming.has(id));
    const batch = roots.length ? roots : Array.from(pending).slice(0, 1);
    for (const id of batch) pending.delete(id);
    columns.push(batch);
  }
  const count = Math.max(columns.length, Math.min(loose.length, 3), 1);
  const rows = Math.max(0, ...columns.map((ids) => ids.length));
  const positions = new Map<string, Point>();
  for (const [i, ids] of columns.entries()) {
    for (const [j, id] of ids.entries()) {
      positions.set(id, {
        x: pad + i * column,
        y: pad + (j + (rows - ids.length) / 2) * row,
      });
    }
  }
  for (const [i, n] of loose.entries()) {
    positions.set(n.id, {
      x: pad + (i % count) * column,
      y: pad + (rows + Math.floor(i / count)) * row,
    });
  }
  return {
    positions,
    width: 2 * pad + count * column - 58,
    height: 2 * pad + (rows + Math.ceil(loose.length / count)) * row - 30,
  };
}

export function connector(a: Point, b: Point) {
  const right = b.x > a.x;
  const x1 = a.x + (right ? cardWidth : 0);
  const x2 = b.x + (right ? 0 : cardWidth);
  const y1 = a.y + cardHeight / 2;
  const y2 = b.y + cardHeight / 2;
  if (!right || b.x - a.x > column) {
    // Route long dependencies around intervening cards.
    const y = right ? 14 : 10;
    const offset = right ? 20 : -20;
    return `M${x1} ${y1} h${offset} V${y} H${x2 - offset} V${y2} H${x2}`;
  }
  const mid = (x1 + x2) / 2;
  return `M${x1} ${y1} C${mid} ${y1},${mid} ${y2},${x2} ${y2}`;
}
