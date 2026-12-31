import type { TopologyEdge, TopologyNode, TopologySnapshot } from '@solomast/api-client';
import type { SemanticTone } from '../../../../../shared/components/ui/badge';

export const kinds: Record<string, string> = {
  project: '项目',
  service: '环境服务',
  site: '网站',
  gateway: '网关',
  runtime: '运行环境',
  device: '设备',
  app: '应用',
  certificate: '证书',
  domain: '域名',
  template: '网站模板',
  database: '数据库',
  storage: '存储',
  tunnel: '隧道',
  external: '外部服务',
  docker: 'Docker 容器',
  nginx: 'Nginx 配置',
  systemd: 'systemd 服务',
  cron: '定时任务',
};
export const relations: Record<string, string> = {
  usesService: '使用服务',
  usesResource: '使用资源',
  runsOn: '运行于',
  configuredOn: '配置位于',
  viaGateway: '经由网关',
  usesApp: '转发至应用',
  usesRuntime: '使用运行环境',
  usesParent: '使用父站目录',
  usesCertificate: '使用证书',
  usesDomain: '绑定域名',
  usesTemplate: '源自网站模板',
  requires: '运行依赖',
  optional: '可选依赖',
  related: '普通关联',
};
export const sources: Record<string, string> = {
  appstore: '应用商店',
  projects: '项目环境',
  ingress: '网站与运行环境',
  manual: '手动标注',
  drift: '配置管理',
};
export const states: Record<string, string> = {
  online: '在线',
  offline: '离线',
  running: '运行中',
  healthy: '健康',
  unavailable: '不可用',
  unknown: '待核实',
  configMatched: '上次核对一致',
  configChanged: '配置有变化',
  missing: '未部署',
  degraded: '异常',
  stopped: '已停止',
  failed: '操作失败',
  backup_failed: '备份失败',
  busy: '操作中',
  draft: '草稿',
  saved: '已保存',
  pending: '待签发',
  conflict: '冲突',
  invalid: '无效',
  discovery: '探索中',
  planning: '规划中',
  building: '开发中',
  testing: '测试中',
  launched: '已上线',
  paused: '已暂停',
  archived: '已归档',
};
export function tone(state: string): SemanticTone {
  if (['online', 'running', 'healthy', 'launched'].includes(state)) return 'ok';
  if (
    ['configChanged', 'offline', 'degraded', 'conflict', 'backup_failed', 'unknown'].includes(state)
  )
    return 'warn';
  if (['failed', 'invalid', 'unavailable'].includes(state)) return 'error';
  return 'neutral';
}
export function optional(e: TopologyEdge) {
  return ['related', 'optional', 'usesTemplate'].includes(e.relation);
}
export function matches(
  node: TopologyNode,
  query: string,
  kind: string,
  state: string,
  env: string,
) {
  return (
    (!kind || node.kind === kind) &&
    (!state || node.state === state) &&
    (!env || node.environment === env) &&
    [node.id, node.label, node.environment, kinds[node.kind]].some((v) =>
      v?.toLowerCase().includes(query.trim().toLowerCase()),
    )
  );
}
export function neighborhood(data: TopologySnapshot, focus: string) {
  const ids = new Set([focus, ...data.dependencies, ...data.dependents]);
  for (const e of data.edges) {
    if (e.consumerId === focus) ids.add(e.providerId);
    if (e.providerId === focus) ids.add(e.consumerId);
  }
  return data.nodes.filter((n) => ids.has(n.id));
}

// The server owns reachability. Breadth-first discovery puts a shortest path first
// while parallel evidence for the same pair remains available under direct relations.
export function tracePaths(focus: string, edges: TopologyEdge[], backwards: boolean) {
  const adj = new Map<string, string[]>();
  for (const e of edges) {
    if (optional(e)) continue;
    const from = backwards ? e.providerId : e.consumerId;
    const to = backwards ? e.consumerId : e.providerId;
    const row = adj.get(from) ?? [];
    row.push(to);
    adj.set(from, row);
  }
  const parents = new Map<string, Set<string>>([[focus, new Set()]]);
  const queue = [focus];
  for (const id of queue) {
    for (const next of adj.get(id) ?? []) {
      if (next === focus) continue;
      if (!parents.has(next)) {
        parents.set(next, new Set());
        queue.push(next);
      }
      parents.get(next)?.add(id);
    }
  }
  return (target: string, expanded: boolean) => {
    const routes: string[][] = [];
    const path: string[] = [];
    const visited = new Set<string>();
    const stack: Iterator<string>[] = [[target].values()];
    let branched = false;
    // Only expand on demand. Dense cycles can have exponentially many simple paths.
    let budget = expanded ? 12000 : parents.size + 1;
    while (stack.length && budget-- > 0) {
      const step = stack.at(-1)?.next();
      if (!step || step.done) {
        stack.pop();
        const last = path.pop();
        if (last) visited.delete(last);
        continue;
      }
      const id = step.value;
      if (visited.has(id)) continue;
      if (id === focus) {
        const route = [...path, focus];
        routes.push(backwards ? route : route.reverse());
        if (!expanded || routes.length > 5) break;
        continue;
      }
      const next = parents.get(id);
      if (!next) continue;
      if (next.size > 1) branched = true;
      path.push(id);
      visited.add(id);
      stack.push(next.values());
    }
    return { routes: routes.slice(0, 5), branched, limited: expanded && stack.length > 0 };
  };
}
