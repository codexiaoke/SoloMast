import type {
  ConfigConsumer,
  ConfigEntry,
  ConfigIndex,
  ConfigRevision,
  ConfigTarget,
} from '@solomast/api-client';

export type Scope = Pick<ConfigEntry, 'projectId' | 'environment' | 'serviceId'>;
export const formats: Record<string, string> = {
  variable: '环境变量',
  env: '.env',
  yaml: 'YAML',
  json: 'JSON',
  properties: 'Properties',
  toml: 'TOML',
};
export const policies: Record<
  string,
  { label: string; hint: string; value: string; unit: string }
> = {
  'runtime.pollSeconds': {
    label: '配置检查间隔',
    hint: '5 至 3600 秒，客户端下次拉取后使用新间隔。',
    value: '30',
    unit: ' 秒',
  },
  'runtime.tokenDays': {
    label: '应用令牌有效期',
    hint: '1 至 365 天，仅用于新签发的令牌。',
    value: '30',
    unit: ' 天',
  },
  'agents.directWrites': {
    label: 'Agent 直接发布',
    hint: '仅允许对该开发或测试服务有写权限的项目 Agent 直接发布普通配置。',
    value: 'false',
    unit: '',
  },
};
export const field =
  'w-full min-w-0 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] text-[var(--sm-text)]';
export const muted = 'text-xs leading-5 text-[var(--sm-text-muted)]';
export function same(a: Scope, b: Scope) {
  return (
    a.projectId === b.projectId && a.environment === b.environment && a.serviceId === b.serviceId
  );
}
export function scopeName(e: Scope, targets: ConfigTarget[]) {
  if (!e.projectId) return '工作空间';
  if (!e.environment) return '项目公共';
  return e.serviceId
    ? `${e.environment} / ${targets.find((t) => t.id === e.serviceId)?.service ?? '原服务已变更'}`
    : e.environment;
}
export function scopes(projectId: string, targets: ConfigTarget[]) {
  const result: Scope[] = [{ projectId, environment: '', serviceId: '' }];
  for (const environment of new Set(targets.map((t) => t.environment))) {
    result.push(
      { projectId, environment, serviceId: '' },
      ...targets
        .filter((t) => t.environment === environment)
        .map((t) => ({ projectId, environment, serviceId: t.id })),
    );
  }
  return result;
}
export function scopeKey(s: Scope) {
  return s.serviceId || (s.environment ? `env:${s.environment}` : 'project');
}
export function blank(scope: Scope): ConfigEntry {
  return { ...scope, name: '', content: '', format: 'variable', removed: false };
}
export function rowsAt(
  data: ConfigIndex,
  { projectId, environment, serviceId }: Scope,
  platform: boolean,
) {
  const scope = { projectId, environment, serviceId };
  const rows = data.entries.filter(
    ({ entry: e }) =>
      (e.format === 'policy') === platform &&
      (!e.projectId || e.projectId === scope.projectId) &&
      (!e.environment || e.environment === scope.environment) &&
      (!e.serviceId || e.serviceId === scope.serviceId),
  );
  const names = platform
    ? Object.keys(policies).filter(
        (k) =>
          k !== 'agents.directWrites' ||
          (scope.serviceId &&
            /^(dev|development|test|testing|开发|开发环境|测试|测试环境)$/i.test(
              scope.environment,
            )),
      )
    : [...new Set(rows.map((r) => r.entry.name))].sort();
  return names
    .map((name) => {
      const matches = rows.filter((r) => r.entry.name === name);
      const own = matches.find((r) => same(r.entry, scope));
      const rank = (r: ConfigRevision) =>
        Number(!!r.entry.projectId) + Number(!!r.entry.environment) + Number(!!r.entry.serviceId);
      const inherited = matches
        .filter((r) => r !== own && !r.entry.removed)
        .sort((a, b) => rank(b) - rank(a))[0];
      const source = own && !own.entry.removed ? own : inherited;
      const fallback = platform
        ? { ...blank(scope), name, format: 'policy', content: policies[name]?.value ?? '' }
        : undefined;
      const effective = source?.entry ?? fallback;
      return {
        name,
        own,
        source,
        effective,
        inherited: inherited?.entry ?? fallback,
        entry: { ...(effective ?? own?.entry ?? blank(scope)), ...scope, removed: false },
      };
    })
    .filter((r) => r.own || r.source || platform);
}
export type Row = ReturnType<typeof rowsAt>[number];
export type Draft = {
  entry: ConfigEntry;
  row?: Row;
  review?: ConfigRevision;
  history?: boolean;
  inheritedHistory?: boolean;
};
export function showValue(e: ConfigEntry | undefined) {
  if (!e || e.removed) return '未设置';
  if (e.format === 'policy')
    return e.name === 'agents.directWrites'
      ? e.content === 'true'
        ? '允许直接发布'
        : '需要审批'
      : e.content + (policies[e.name]?.unit ?? '');
  return e.content || '（空值）';
}
export function receipt(c: ConfigConsumer, t: ConfigTarget | undefined) {
  if (!t || t.environment !== c.environment || t.service !== c.service) return '服务已变更';
  if (Date.parse(c.expiresAt) <= Date.now()) return '令牌已过期';
  if (c.reported === t.version && c.result === 'failed') return '应用失败';
  if (c.reported === t.version && c.result === 'written') return '已写入 · 待核实';
  if (c.applied === t.version) return '已确认生效';
  return c.lastSeen ? '待确认新版本' : '等待首次拉取';
}
export function dateLabel(s: string) {
  return new Date(s).toLocaleString('zh-CN', { hour12: false });
}
export function references(text: string) {
  return [...new Set(text.match(/\$\{(?:connection|secret)\.[A-Za-z0-9_.-]+\}/g) ?? [])];
}
