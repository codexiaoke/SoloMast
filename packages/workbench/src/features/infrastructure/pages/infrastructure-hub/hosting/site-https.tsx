import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { selectable } from './certificate-model';
import { CertificateRequest } from './certificate-request';
import { TXTRecords } from './certificate-txt';
import { type EditProps, Field, Input, line, Pick, Toggle, warn } from './fields';
import { type Item, problem, useChange } from './hosting';
import { domainError, splitLines } from './website-model';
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

export function SiteHTTPS({ v, patch, items, apps, item }: EditProps) {
  const [request, show] = useState(false);
  const [order, setOrder] = useState('');
  const verify = useChange();
  const pending = items.find((r) => r.id === order && r.tlsState === 'pendingDNS');
  const gateway = items.find(
    (r) => r.spec.kind === 'gateway' && r.spec.deviceId === v.deviceId,
  )?.spec;
  const caddy = gateway?.engine === 'caddy';
  const hosts = splitLines(v.hosts?.join(' ') ?? '').map((h) => h.toLowerCase());
  const available = items.filter((r) => selectable(r, hosts));
  const selected = available.find((r) => r.id === v.certificateId);
  const enabled = !!v.tls && v.tls !== 'off';
  const valid = hosts.length > 0 && !domainError(hosts);
  function bind(certificateId: string) {
    setOrder('');
    patch({
      tls: 'certificate',
      certificateId,
      forceHttps: enabled ? v.forceHttps : true,
      autoRenew: false,
      acmeTerms: false,
    });
  }
  return (
    <section aria-label="HTTPS 设置" className="sm:col-span-2 space-y-4 text-[13px]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Toggle
          label="启用 HTTPS"
          value={enabled}
          set={(on) => {
            if (on && (!caddy || available.length))
              bind(available.length === 1 ? (available[0]?.id ?? '') : '');
            else
              patch({
                tls: on ? 'auto' : 'off',
                forceHttps: on,
                certificateId: '',
                hsts: false,
                hstsSubdomains: false,
                http3: false,
                tlsPolicy: '',
              });
          }}
        />
        {enabled && gateway && (
          <span className={muted}>HTTPS 端口 {gateway.httpsPort} · 在网关设置中修改</span>
        )}
      </div>
      {enabled && (
        <>
          {caddy && (
            <SegmentedControl
              ariaLabel="证书来源"
              value={v.tls ?? 'certificate'}
              onChange={(tls) => patch({ tls, certificateId: '' })}
              options={[
                { id: 'auto', label: 'Caddy 自动管理' },
                { id: 'certificate', label: '选择证书' },
              ]}
            />
          )}
          {v.tls === 'auto' ? (
            <p className={muted}>
              Caddy 负责签发和续签，请确保域名已解析到这台服务器并且公网端口可达。
            </p>
          ) : v.tls === 'acme' ? (
            <>
              <p className={muted}>
                此网站仍由原有 ACME 账户续签。切换到独立证书后，发布才会生效。
              </p>
              <Input
                label="ACME 账户邮箱"
                value={v.acmeEmail}
                set={(acmeEmail) => patch({ acmeEmail, acmeTerms: false })}
              />
              <Toggle
                label="我同意 Let’s Encrypt 服务条款"
                value={v.acmeTerms}
                set={(acmeTerms) => patch({ acmeTerms })}
              />
              <Toggle
                label="自动续期"
                value={v.autoRenew}
                set={(autoRenew) => patch({ autoRenew })}
              />
              <Button size="sm" variant="secondary" onClick={() => bind('')}>
                切换到独立证书
              </Button>
            </>
          ) : (
            <>
              <div className="flex flex-wrap items-end gap-2">
                <div className="min-w-48 flex-1">
                  <Pick
                    label="HTTPS 证书"
                    value={selected?.id ?? ''}
                    set={bind}
                    options={[
                      { id: '', label: available.length ? '请选择证书' : '暂无匹配证书' },
                      ...available.map((r) => ({
                        id: r.id,
                        label: r.spec.name,
                        description: `${r.spec.hosts?.join('、')} · ${r.spec.expires} 到期`,
                      })),
                    ]}
                  />
                </div>
                <Button
                  variant="secondary"
                  disabled={!valid || verify.isPending}
                  onClick={() => show(true)}
                >
                  申请免费证书
                </Button>
              </div>
              {selected ? (
                <p className={`${muted} break-all`}>
                  {selected.spec.issuer || '已有证书'} · {selected.spec.expires} 到期 · 覆盖{' '}
                  {hosts.join('、')}
                </p>
              ) : (
                <p className={v.certificateId ? warn : muted}>
                  {!valid
                    ? '请先添加有效域名。'
                    : v.certificateId
                      ? '当前证书已失效或未覆盖全部域名，请重新选择。'
                      : '仅列出有效且覆盖全部域名的证书。也可以在「证书」中上传或自签。'}
                </p>
              )}
              {pending && (
                <>
                  <TXTRecords rows={pending.challenges ?? []} />
                  <Button
                    disabled={verify.isPending}
                    onClick={() =>
                      verify.mutate(
                        { action: 'verify', id: pending.id, revision: pending.revision },
                        { onSuccess: () => bind(pending.id) },
                      )
                    }
                  >
                    验证并使用
                  </Button>
                </>
              )}
              {verify.error && <p className={warn}>{problem(verify.error)}</p>}
            </>
          )}
          <Toggle
            label="HTTP 跳转 HTTPS"
            value={v.forceHttps}
            set={(forceHttps) => patch({ forceHttps })}
          />
          {item && (
            <div className={`${line} space-y-4`}>
              <Pick
                label="TLS 协议"
                value={v.tlsPolicy ?? ''}
                set={(tlsPolicy) => patch({ tlsPolicy })}
                options={[
                  { id: '', label: '跟随网关' },
                  { id: 'compatible', label: 'TLS 1.2 和 1.3' },
                  { id: 'modern', label: '仅 TLS 1.3' },
                ]}
              />
              <Field
                label="HTTP/3"
                hint={
                  gateway?.engine === 'nginx'
                    ? '需要 Nginx 启用 QUIC 模块，并开放 HTTPS 对应的 UDP 端口。'
                    : '由网关提供协议支持。'
                }
              >
                {gateway?.engine === 'nginx' ? (
                  <Toggle label="启用 HTTP/3" value={v.http3} set={(http3) => patch({ http3 })} />
                ) : (
                  <span className={muted}>
                    {caddy ? 'Caddy 自动管理' : '当前网关不提供单站开关'}
                  </span>
                )}
              </Field>
              <Field
                label="严格传输安全"
                hint="启用后，浏览器将在一年内强制使用 HTTPS。请确认站点证书长期有效。"
              >
                <div className="flex flex-wrap gap-4">
                  <Toggle
                    label="启用 HSTS"
                    value={v.hsts}
                    set={(hsts) => patch({ hsts, hstsSubdomains: hsts && v.hstsSubdomains })}
                  />
                  {v.hsts && (
                    <Toggle
                      label="包括所有子域名"
                      value={v.hstsSubdomains}
                      set={(hstsSubdomains) => patch({ hstsSubdomains })}
                    />
                  )}
                </div>
              </Field>
            </div>
          )}
        </>
      )}
      {request && (
        <CertificateRequest
          items={items}
          apps={apps}
          hosts={hosts}
          device={v.deviceId}
          close={() => show(false)}
          done={(id, state) => {
            show(false);
            if (state === 'pendingDNS') setOrder(id);
            else bind(id);
          }}
        />
      )}
    </section>
  );
}
