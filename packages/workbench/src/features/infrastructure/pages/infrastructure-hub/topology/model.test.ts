import type { TopologyEdge, TopologyNode, TopologySnapshot } from '@solomast/api-client';
import { expect, it } from 'vitest';
import { cardHeight, cardWidth, connector, layout, visibleNodes } from './layout';
import { matches, neighborhood, tracePaths } from './model';

function node(id: string): TopologyNode {
  return {
    id,
    kind: 'service',
    state: 'healthy',
    label: id.toUpperCase(),
    environment: 'production',
    updatedAt: '',
    manual: false,
    pending: false,
  };
}
function edge(consumerId: string, providerId: string, relation = 'requires'): TopologyEdge {
  return {
    consumerId,
    providerId,
    relation,
    source: 'manual',
    version: 1,
    verifiedAt: '',
    manualId: `${consumerId}/${providerId}`,
  };
}
const edges = [
  edge('shop', 'api'),
  edge('shop', 'proxy'),
  edge('proxy', 'host'),
  edge('api', 'host'),
  edge('proxy', 'host', 'runsOn'),
  edge('host', 'api'),
  edge('shop', 'host', 'optional'),
  edge('host', 'notes', 'related'),
];
it('finds separate routes through a diamond without repeating a resource or optional shortcut', () => {
  const forward = tracePaths('shop', edges, false);
  const backward = tracePaths('host', edges, true);
  const routes = [
    ['shop', 'api', 'host'],
    ['shop', 'proxy', 'host'],
  ];
  for (const result of [forward('host', true), backward('shop', true)]) {
    expect(result.routes).toHaveLength(2);
    expect(result.routes).toEqual(expect.arrayContaining(routes));
    expect(result.limited).toBe(false);
  }
  expect(forward('host', false).routes).toHaveLength(1);
  expect(forward('notes', true).routes).toEqual([]);
  expect(backward('shop', false).branched).toBe(true);
});

it('keeps a direct route first, bounds expansion and ignores parallel evidence', () => {
  const alternatives = Array.from({ length: 8 }, (_, i) => [
    edge('a', String(i)),
    edge(String(i), 'b'),
  ]).flat();
  const paths = tracePaths('b', [...alternatives, edge('a', 'b'), edge('a', 'b')], true);
  expect(paths('a', false).routes).toEqual([['a', 'b']]);
  const result = paths('a', true);
  expect(result.limited).toBe(true);
  expect(result.routes).toHaveLength(5);
});

it('filters a focused inventory while keeping immediate non-blocking peers', () => {
  const graph: TopologySnapshot = {
    nodes: ['shop', 'api', 'host', 'notes', 'unused'].map(node),
    edges,
    dependencies: ['api'],
    dependents: ['shop'],
    incomplete: false,
  };
  const scope = neighborhood(graph, 'host');
  expect(scope.map((n) => n.id)).toEqual(['shop', 'api', 'host', 'notes']);
  expect(scope.filter((n) => matches(n, ' API ', 'service', 'healthy', 'production'))).toEqual([
    node('api'),
  ]);
  expect(matches(node('shop'), '', 'service', 'healthy', 'test')).toBe(false);
  expect(matches(node('shop'), '', 'app', '', '')).toBe(false);
  expect(matches(node('shop'), '', '', 'offline', '')).toBe(false);
});
it('places cyclic, isolated and connected resources without overlapping or clipping', () => {
  const nodes = ['shop', 'api', 'proxy', 'host', 'notes', 'unrelated', 'other'].map(node);
  const { positions, width, height } = layout(nodes, edges);
  expect(positions.size).toBe(nodes.length);
  for (const [id, p] of positions) {
    expect(p.x + cardWidth).toBeLessThanOrEqual(width);
    expect(p.y + cardHeight).toBeLessThanOrEqual(height);
    for (const [other, q] of positions) {
      if (other === id) continue;
      expect(Math.abs(p.x - q.x) >= cardWidth || Math.abs(p.y - q.y) >= cardHeight).toBe(true);
      expect(connector(p, q)).not.toContain('NaN');
    }
  }
});

it('keeps the selected resource and its neighbors when the canvas is full', () => {
  const isolated = Array.from({ length: 80 }, (_, i) => node(String(i)));
  const nodes = [...isolated, node('shop'), node('db'), node('host')];
  const edges = [edge('shop', 'db'), edge('db', 'host')];
  expect(
    visibleNodes(nodes, edges, 'host')
      .slice(0, 3)
      .map((n) => n.id),
  ).toEqual(['host', 'db', 'shop']);
  const overview = visibleNodes(nodes, edges);
  expect(overview).toHaveLength(48);
  expect(overview[0]?.id).toBe('db');
  expect(new Set(overview.map((n) => n.id)).size).toBe(48);
  expect(visibleNodes(isolated, edges, 'host')).toEqual(isolated.slice(0, 48));
});
it('keeps template provenance out of runtime paths', () => {
  const paths = tracePaths(
    'site',
    [edge('site', 'template', 'usesTemplate'), edge('site', 'domain', 'usesDomain')],
    false,
  );
  expect(paths('template', true).routes).toHaveLength(0);
  expect(paths('domain', true).routes).toEqual([['site', 'domain']]);
});
