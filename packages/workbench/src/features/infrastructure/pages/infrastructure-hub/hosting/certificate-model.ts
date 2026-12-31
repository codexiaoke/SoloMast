import type { Item, Spec } from './hosting';
import { domainError, expiryText, splitLines } from './website-model';

export const managedLabel = 'SoloMast 托管';
export function issuerName(v: Spec, items: Item[]) {
  if (v.type !== 'acme') return undefined;
  if (!v.accountId) return managedLabel;
  return items.find((item) => item.id === v.accountId)?.spec.name ?? '账户不可用';
}
export const algorithms = { ec256: 'ECDSA P-256', ec384: 'ECDSA P-384' };
export const methods: Record<string, string> = {
  http: 'HTTP 验证',
  dns: 'DNS 自动解析',
  manual: 'DNS 手动解析',
};
export const source: Record<string, string> = {
  acme: 'Let’s Encrypt',
  ca: '本地 CA',
  self: '自签证书',
  upload: '上传证书',
};
export const events: Record<string, string> = {
  created: '已保存申请信息',
  saved: '已保存证书',
  issued: '签发成功',
  issue: '开始申请',
  edited: '已更新配置',
  verify: '开始验证 TXT 记录',
  pendingDNS: '等待添加 TXT 记录',
  renew: '开始续签',
  failed: '签发失败，已有证书保持不变',
  cleanupFailed: '验证记录清理失败，请检查 DNS 或网关',
  deployed: '已部署证书',
  deployFailed: '部署失败，请检查网关与设备状态',
};
export function covered(cert: Spec, hosts: string[]) {
  return (
    hosts.length > 0 &&
    hosts.every((name) =>
      cert.hosts?.some(
        (h) =>
          h === name ||
          (h.startsWith('*.') &&
            name.includes('.') &&
            name.slice(name.indexOf('.')) === h.slice(1)),
      ),
    )
  );
}
export function selectable(item: Item, hosts: string[]) {
  return (
    item.spec.kind === 'certificate' &&
    item.state === 'saved' &&
    !!item.spec.expires &&
    expiryText(item.spec.expires) !== '已过期' &&
    covered(item.spec, hosts)
  );
}
export function bindings(items: Item[], id: string) {
  return items.filter(
    (r) => r.spec.kind === 'site' && (r.spec.certificateId === id || r.activeCertificateId === id),
  );
}
export function certificateState(r: Item) {
  if (r.state === 'busy') return '处理中';
  if (r.tlsState === 'pendingDNS') return '待验证';
  if (r.tlsState === 'failed') return r.spec.expires ? '续签失败' : '申请失败';
  if (!r.spec.expires) return '待申请';
  return expiryText(r.spec.expires) || '有效';
}
export function hostList(text: string) {
  return splitLines(text.toLowerCase());
}
export function orderError(names: string[], method: string) {
  if (!names.length) return '请填写主域名。';
  if (names.some((n) => n.startsWith('*.') && method === 'http'))
    return '泛域名需要使用 DNS 验证。';
  if (
    method &&
    names.some((n) => !n.replace(/^\*\./, '').includes('.') || /^\d+\.\d+\.\d+\.\d+$/.test(n))
  )
    return '免费证书需要公网域名。';
  return domainError(names.map((n) => n.replace(/^\*\./, 'wildcard.')));
}
export function downloadPEM(name: string, text: string) {
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([text], { type: 'application/x-pem-file' }));
  link.download = `${name.replace(/[^a-zA-Z0-9._-]/g, '_')}.pem`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}
