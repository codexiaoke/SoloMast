import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { type EditProps, Input, Pick as SelectField, Toggle, warn } from './fields';
import type { Item, Spec } from './hosting';
import { splitLines } from './website-model';

export function tlsSummary(item: Item) {
  if (item.tlsState === 'failed')
    return item.tlsExpires
      ? `更新失败 · 原证书 ${item.tlsExpires.slice(0, 10)} 到期`
      : '证书申请失败';
  if (item.tlsExpires)
    return `Let’s Encrypt · ${item.tlsExpires.slice(0, 10)} 到期 · ${item.tlsRenew ? '自动续期' : '手动续期'}`;
  if (item.spec.tls === 'auto') return 'Caddy 自动签发与续期';
  if (item.spec.tls === 'acme') return 'Let’s Encrypt · 发布时申请';
  return item.spec.tls === 'certificate' ? '使用已有证书' : '仅 HTTP';
}

function covers(cert: Spec, name: string) {
  return cert.hosts?.some(
    (h) =>
      h === name ||
      (h.startsWith('*.') && name.includes('.') && name.slice(name.indexOf('.')) === h.slice(1)),
  );
}

export function SiteHTTPS({ v, patch, items }: Pick<EditProps, 'v' | 'patch' | 'items'>) {
  const gateway = items.find(
    (r) => r.spec.kind === 'gateway' && v.deviceId && r.spec.deviceId === v.deviceId,
  );
  const certs = items.filter((r) => r.spec.kind === 'certificate');
  const hosts = splitLines(v.hosts?.join(' ') ?? '').map((s) => s.toLowerCase());
  const cert = certs.find((c) => c.id === v.certificateId);
  const missing = cert ? hosts.filter((h) => !covers(cert.spec, h)) : [];
  const caddy = gateway?.spec.engine === 'caddy';
  const free = v.tls === 'acme' || v.tls === 'auto';
  const enabled = free || v.tls === 'certificate';
  return (
    <section
      aria-label="HTTPS 设置"
      className="sm:col-span-2 space-y-3 border-y border-[var(--sm-hairline)] py-3"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-medium">HTTPS</span>
        <SegmentedControl
          ariaLabel="证书来源"
          value={free ? 'free' : v.tls === 'certificate' ? 'certificate' : 'off'}
          onChange={(id) => {
            if ((free && id === 'free') || v.tls === id) return;
            const tls = id === 'free' ? (caddy ? 'auto' : 'acme') : id;
            patch({
              tls,
              certificateId: '',
              forceHttps: tls !== 'off',
              autoRenew: tls === 'acme',
              acmeTerms: false,
            });
          }}
          options={[
            { id: 'off', label: '仅 HTTP' },
            { id: 'free', label: '申请免费证书' },
            { id: 'certificate', label: '已有证书' },
          ]}
        />
      </div>
      {v.tls === 'acme' && (
        <>
          <div className="grid gap-x-4 gap-y-3 sm:grid-cols-2">
            <Input
              label="ACME 账户邮箱"
              required
              placeholder="admin@example.com"
              value={v.acmeEmail}
              set={(acmeEmail) => patch({ acmeEmail, acmeTerms: false })}
              hint="首次申请时自动注册，之后复用该账户。"
            />
            <div className="space-y-1.5">
              <p className="font-medium">Let’s Encrypt · HTTP 验证</p>
              <p className={gateway && gateway.spec.port !== 80 ? warn : muted}>
                {gateway && gateway.spec.port !== 80
                  ? '请先将网关 HTTP 端口调整为 80。'
                  : '全部域名需解析到此服务器，公网可通过 80 端口访问。'}
              </p>
              <p className={muted}>
                {hosts.length ? `一张证书覆盖 ${hosts.length} 个域名` : '添加域名后即可申请'}
                {!gateway
                  ? ' · 请先配置网关'
                  : gateway.state !== 'running' || gateway.applied !== gateway.revision
                    ? ' · 请先启用网关'
                    : ''}
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1">
            <Toggle
              label="我同意 Let’s Encrypt 服务条款"
              value={v.acmeTerms}
              set={(acmeTerms) => patch({ acmeTerms })}
            />
            <a
              href="https://letsencrypt.org/repository/"
              className="ml-1 text-xs text-[var(--sm-tint-indigo-fg)] hover:underline"
              target="_blank"
              rel="noreferrer"
            >
              查看条款 ↗
            </a>
          </div>
        </>
      )}
      {v.tls === 'auto' && (
        <p className={muted}>
          发布后由 Caddy 自动申请和续期。请确保所有域名解析到这台服务器，并开放公网 80 和 443 端口。
        </p>
      )}
      {v.tls === 'certificate' && (
        <SelectField
          label="HTTPS 证书"
          value={v.certificateId}
          set={(certificateId) => patch({ certificateId })}
          options={certs.map((r) => ({
            id: r.id,
            label: r.spec.name,
            description: `${r.spec.hosts?.join('、')} · ${r.spec.expires} 到期`,
          }))}
          hint={
            !certs.length ? (
              '请在「证书」中上传或生成证书。'
            ) : missing.length ? (
              <span className={warn}>
                请核实证书是否覆盖 {missing.join('、')}，发布前会检查实际证书。
              </span>
            ) : (
              '证书需覆盖全部绑定域名。'
            )
          }
        />
      )}
      {enabled && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-1">
          <Toggle
            label="HTTP 跳转 HTTPS"
            value={v.forceHttps}
            set={(forceHttps) => patch({ forceHttps })}
          />
          {v.tls === 'acme' && (
            <Toggle
              label="自动续期"
              value={v.autoRenew}
              set={(autoRenew) => patch({ autoRenew })}
            />
          )}
        </div>
      )}
    </section>
  );
}
