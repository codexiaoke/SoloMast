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
    action: '申请证书',
    empty: '管理独立证书、签发账户和网站部署。',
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
  if (s.tls !== 'acme') {
    delete next.autoRenew;
    delete next.acmeTerms;
    delete next.acmeEmail;
  } else {
    next.acmeEmail = s.acmeEmail?.trim().toLowerCase();
  }
  if (s.tls !== 'certificate') delete next.certificateId;
  if (!s.tls || s.tls === 'off') {
    delete next.hsts;
    delete next.hstsSubdomains;
    delete next.http3;
    delete next.tlsPolicy;
    delete next.forceHttps;
  }
  if (s.type === 'app' && !s.appId) next.target = '';
  if (s.type === 'runtime' && !s.runtimeId) next.target = '';
  if (s.hosts) next.hosts = splitLines(s.hosts.join(' ')).map((h) => h.toLowerCase());
  if (s.backends) next.backends = splitLines(s.backends.join(' '));
  next.name = s.name.trim() || next.hosts?.[0] || '';
  return next;
}
export function domainError(hosts: string[]) {
  if (hosts.length > 48) return '每个网站最多绑定 48 个域名。';
  const seen = new Set<string>();
  for (const host of hosts) {
    if (host.startsWith('*.'))
      return '请逐个填写具体域名。使用泛域名证书时，可在 HTTPS 中选择已有证书。';
    if (seen.has(host)) return `域名 ${host} 重复了，请移除其中一项。`;
    if (
      host.length > 253 ||
      !host.split('.').every((part) => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(part))
    )
      return `请检查 ${host}，只填写域名或 IPv4，无需协议、端口和路径。`;
    seen.add(host);
  }
  return '';
}
export function acmeHostError(hosts: string[], method: string) {
  for (const host of hosts) {
    const name = host.replace(/^\*\./, '');
    const error = '免费证书需要公网域名或公网 IPv4 地址。';
    if (!name.includes('.') || name.endsWith('.localhost')) return error;
    if (!/^[\d.]+$/.test(name)) continue;
    if (method !== 'http' || name !== host) return '公网 IPv4 仅支持 HTTP 验证。';
    const parts = name.split('.');
    if (
      parts.length !== 4 ||
      parts.some((part) => !/^(0|[1-9]\d{0,2})$/.test(part) || Number(part) > 255)
    )
      return error;
    const a = Number(parts[0]);
    const b = Number(parts[1]);
    if (
      a === 0 ||
      a === 10 ||
      a === 127 ||
      a >= 224 ||
      (a === 100 && b >= 64 && b <= 127) ||
      (a === 169 && b === 254) ||
      (a === 172 && b >= 16 && b <= 31) ||
      (a === 192 && b === 168) ||
      (a === 198 && (b === 18 || b === 19)) ||
      ['192.0.0.', '192.0.2.', '192.88.99.', '198.51.100.', '203.0.113.'].some((prefix) =>
        name.startsWith(prefix),
      )
    )
      return error;
  }
  return '';
}
export function webError(v: Spec) {
  if (v.kind === 'site' && !stream(v)) {
    if (!v.hosts?.length) return '请填写网站域名或 IPv4 地址。';
    const issue = domainError(v.hosts);
    if (issue) return issue;
    if (v.tls === 'acme') {
      const invalid = acmeHostError(v.hosts, 'http');
      if (invalid) return invalid;
      if (!v.acmeEmail || !/^\S+@[^@\s]+\.[^@\s]+$/.test(v.acmeEmail))
        return '请填写有效的 ACME 账户邮箱。';
      if (!v.acmeTerms) return '申请前需同意 Let’s Encrypt 服务条款。';
    }
  }
  if (!v.name) return '请输入名称。';
  if (v.kind === 'gateway' && v.port === v.httpsPort) return 'HTTP 和 HTTPS 端口需分别设置。';
  if (v.kind === 'site') {
    if (stream(v)) return v.backends?.length ? '' : '请至少填写一个转发节点。';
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
  const tls = s.tls === 'auto' || s.tls === 'acme' || s.tls === 'certificate';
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

export function usesAsset(site: Spec, id: string, asset: Spec) {
  if (site.kind !== 'site') return false;
  switch (asset.kind) {
    case 'domain':
      return site.hosts?.some((h) => h === asset.name || h.endsWith(`.${asset.name}`)) ?? false;
    case 'certificate':
      return site.certificateId === id;
    case 'template':
      return site.templateId === id;
    case 'gateway':
      return !!asset.deviceId && site.deviceId === asset.deviceId;
    default:
      return false;
  }
}

export function expiryText(expires: string, now = new Date()) {
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const days = Math.round((Date.parse(expires) - today) / 86400000);
  if (days < 0) return '已过期';
  if (days === 0) return '今天到期';
  if (days <= 30) return `剩余 ${days} 天`;
  return '';
}
