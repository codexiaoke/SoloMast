import type { AppInstance } from '@solomast/api-client';
import { bindings } from '../apps/runtime-model';
import { readCompose } from '../apps/template-code';
import type { Item, Spec } from './hosting';

export const views = {
  sites: {
    kind: 'site',
    label: '网站',
    action: '创建网站',
    empty: '托管静态文件，或给应用和已有服务绑定访问地址。',
  },
  domains: {
    kind: 'domain',
    label: '域名',
    action: '登记域名',
    empty: '登记域名后，可查看解析结果、到期日期和关联网站。',
  },
  certificates: {
    kind: 'certificate',
    label: '证书',
    action: '添加证书',
    empty: '上传已有证书或生成自签证书。自动 HTTPS 可在网站配置中开启。',
  },
  templates: {
    kind: 'template',
    label: '网站模板',
    action: '创建模板',
    empty: '保存可复用的网页和 ZIP 文件，建站时填写模板变量。',
  },
  gateways: {
    kind: 'gateway',
    label: '网关设置',
    action: '配置网关',
    empty: '为服务器配置 OpenResty、Caddy，或接入已有 Nginx。',
  },
} as const;
export type View = keyof typeof views;
export function initialSpec(view: View, deviceId: string, items: Item[]): Spec {
  const gateway = items.find((r) => r.spec.kind === 'gateway' && r.spec.deviceId === deviceId);
  const kind = views[view].kind;
  const base = { kind, name: '' };
  switch (view) {
    case 'gateways':
      return { ...base, name: '主网关', deviceId, port: 80, httpsPort: 443, engine: 'openresty' };
    case 'domains':
      return { ...base, currency: 'CNY' };
    case 'certificates':
      return { ...base, type: 'upload' };
    case 'templates':
      return {
        ...base,
        format: 'html',
        content:
          '<!doctype html>\n<html lang="zh-CN">\n  <meta charset="utf-8">\n  <title>{{标题}}</title>\n  <h1>{{标题}}</h1>\n</html>',
      };
    default:
      return {
        ...base,
        deviceId,
        type: 'static',
        format: 'html',
        gzip: true,
        forceHttps: true,
        tls: gateway?.spec.engine === 'caddy' ? 'auto' : 'off',
        websocket: true,
      };
  }
}
export function addresses(i: { current: Pick<AppInstance['current'], 'compose' | 'params'> }) {
  return readCompose(i.current.compose).services.flatMap((service) =>
    bindings(service).flatMap((b) => {
      const host = b.host.replace(
        /\$\{(\w+)(?::-(\d+))?\}/g,
        (_, key, fallback) => i.current.params[key] ?? fallback ?? '',
      );
      return /^\d+$/.test(host) && !b.target.endsWith('/udp')
        ? [{ id: `http://127.0.0.1:${host}`, label: `${service.name} · 127.0.0.1:${host}` }]
        : [];
    }),
  );
}
export function bindApp(i: AppInstance) {
  return { appId: i.id, deviceId: i.deviceId, type: 'app', target: addresses(i)[0]?.id ?? '' };
}
export function splitLines(text: string) {
  return text
    .split(/[\s,，]+/)
    .map((v) => v.trim())
    .filter(Boolean);
}
export const stream = (s: Spec) => s.type === 'tcp' || s.type === 'udp';
export function normalize(s: Spec) {
  const next = { ...s };
  if (s.type === 'app' && !s.appId) next.target = '';
  if (s.type === 'runtime' && !s.runtimeId) next.target = '';
  if (s.hosts) next.hosts = splitLines(s.hosts.join(' ')).map((h) => h.toLowerCase());
  if (s.backends) next.backends = splitLines(s.backends.join(' '));
  next.name = s.name.trim() || next.hosts?.[0] || '';
  return next;
}
export function webError(v: Spec) {
  if (!v.name) return '请输入名称。';
  if (v.kind === 'gateway' && v.port === v.httpsPort) return 'HTTP 和 HTTPS 端口需分别设置。';
  if (v.kind === 'site') {
    if (stream(v)) return v.backends?.length ? '' : '请至少填写一个转发节点。';
    if (!v.hosts?.length) return '请填写网站域名或 IPv4 地址。';
    if (v.tls === 'certificate' && !v.certificateId) return '请选择覆盖所有域名的证书。';
    if (v.type === 'static' && !v.content && !v.directory)
      return '请提供网页内容、ZIP 文件或服务器目录。';
    if (v.type === 'child' && (!v.parentId || !v.directory)) return '请选择父网站并填写子目录。';
    if (
      !['child', 'static', 'redirect'].includes(v.type ?? '') &&
      !/^https?:\/\/[^/]+:\d+$/.test(v.target ?? '')
    )
      return '请填写带协议和端口的目标地址，例如 http://127.0.0.1:8080。';
    if (v.routes?.some((r) => !r.path.startsWith('/') || r.path === '/' || !r.target))
      return '请补全路径规则，根路径由网站来源处理。';
  }
  return '';
}
export function siteUrl(s: Spec, gw?: Spec) {
  if (!s.hosts?.[0] || stream(s)) return '';
  const tls = s.tls === 'auto' || s.tls === 'certificate';
  const port = tls ? gw?.httpsPort : gw?.port;
  return `${tls ? 'https' : 'http'}://${s.hosts[0]}${port && port !== (tls ? 443 : 80) ? `:${port}` : ''}`;
}
export function fillTemplate(input: string, values: Record<string, string>) {
  return input.replace(/\{\{([^{}\n]+)\}\}/g, (_, k: string) =>
    (values[k.trim()] ?? '')
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;')
      .replaceAll("'", '&#39;'),
  );
}
