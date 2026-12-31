import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { KeyIcon, PlusIcon, ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { field, muted } from '../apps/store';
import { AccountList, DNSAccounts } from './certificate-accounts';
import { CertificateDetail } from './certificate-detail';
import { UploadCertificate } from './certificate-material';
import { bindings, certificateState, methods, source } from './certificate-model';
import { CertificateRequest } from './certificate-request';
import { Toggle, warn } from './fields';
import { type Item, problem, useChange } from './hosting';
import { RenewCertificate } from './operations';
import { tlsSummary } from './site-https';

interface Props {
  items: Item[];
  apps: AppStoreIndex;
  openSite: (r: Item) => void;
}

function Renewal({ item }: { item: Item }) {
  const save = useChange();
  return item.spec.type === 'acme' && item.spec.validation !== 'manual' ? (
    <div>
      <fieldset disabled={save.isPending || item.state === 'busy'}>
        <Toggle
          label={item.spec.autoRenew ? '开启' : '关闭'}
          value={item.spec.autoRenew}
          set={(autoRenew) =>
            save.mutate({
              action: 'editCertificate',
              id: item.id,
              revision: item.revision,
              spec: { ...item.spec, autoRenew },
            })
          }
        />
      </fieldset>
      {save.error && (
        <p role="alert" className={warn}>
          {problem(save.error)}
        </p>
      )}
    </div>
  ) : (
    <span className={muted}>{item.spec.validation === 'manual' ? '手动验证' : '—'}</span>
  );
}
export function CertificateCenter({ items, apps, openSite }: Props) {
  const [mode, set] = useState('');
  const [selected, select] = useState('');
  const [search, filter] = useState('');
  const [type, pick] = useState('');
  const certs = items.filter((r) => r.spec.kind === 'certificate');
  const active = certs.find((r) => r.id === selected);
  const legacy = items.filter(
    (r) =>
      r.spec.kind === 'site' &&
      r.applied > 0 &&
      (r.tlsExpires || r.activeTls === 'auto' || r.activeTls === 'acme'),
  );
  const matches = (text: string) => text.toLowerCase().includes(search.trim().toLowerCase());
  const account = (r: Item) => items.find((a) => a.id === r.spec.accountId)?.spec.name;
  const rows = certs.filter(
    (r) =>
      (!type || r.spec.type === type || (type === 'ca' && r.spec.type === 'self')) &&
      matches(
        [r.spec.name, r.spec.hosts?.join(' '), r.spec.issuer, account(r), r.spec.note].join(' '),
      ),
  );
  function detail(id: string, tab = 'info') {
    select(id);
    set(tab);
  }
  const close = () => {
    set('');
    select('');
  };
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <Button onClick={() => set('request')}>
          <PlusIcon size={14} />
          申请证书
        </Button>
        <Button variant="secondary" onClick={() => set('upload')}>
          上传证书
        </Button>
        <Button variant="secondary" onClick={() => set('self')}>
          自签证书
        </Button>
        <div className="flex flex-wrap gap-1 sm:ml-auto">
          <Button variant="ghost" onClick={() => set('ca')}>
            <ShieldIcon size={14} />
            本地 CA
          </Button>
          <Button variant="ghost" onClick={() => set('accounts')}>
            <KeyIcon size={14} />
            ACME 账户
          </Button>
          <Button variant="ghost" onClick={() => set('dns')}>
            DNS 账户
          </Button>
        </div>
      </div>
      {!!certs.length && (
        <div className="flex flex-wrap items-center gap-2">
          <input
            type="search"
            aria-label="搜索证书"
            placeholder="搜索域名、名称、账户或签发机构"
            className={`${field} max-w-[330px]`}
            value={search}
            onChange={(e) => filter(e.target.value)}
          />
          <PopoverSelect
            ariaLabel="证书来源"
            value={type}
            onChange={pick}
            options={[
              { id: '', label: '全部来源' },
              { id: 'acme', label: 'Let’s Encrypt' },
              { id: 'upload', label: '上传证书' },
              { id: 'ca', label: '自签证书' },
            ]}
          />
          <span className={`${muted} ml-auto`}>{rows.length} 张证书</span>
        </div>
      )}
      {rows.length ? (
        <div className="min-w-0 overflow-x-auto">
          <table className="w-full min-w-[830px] text-left text-[13px]">
            <thead className={muted}>
              <tr>
                {[
                  '主域名 / 其他域名',
                  '账户 / 验证方式',
                  '签发机构',
                  '状态',
                  '自动续签',
                  '到期时间',
                  '操作',
                ].map((label) => (
                  <th
                    key={label}
                    className="whitespace-nowrap border-y border-[var(--sm-hairline)] py-3 pr-4 font-medium last:pr-0 last:text-right"
                  >
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--sm-hairline)]">
              {rows.map((r) => {
                const v = r.spec;
                const status = certificateState(r);
                const linked = bindings(items, r.id);
                const stale = linked.filter(
                  (i) =>
                    i.activeCertificateId === r.id &&
                    (!v.fingerprint || v.fingerprint !== i.installedFingerprint),
                );
                return (
                  <tr key={r.id}>
                    <td className="max-w-64 break-all py-4 pr-4">
                      <button
                        type="button"
                        onClick={() => detail(r.id)}
                        className="text-left font-semibold hover:underline"
                      >
                        {v.hosts?.[0] || v.name}
                      </button>
                      {v.hosts && v.hosts.length > 1 && (
                        <p className={muted}>{v.hosts.slice(1).join('、')}</p>
                      )}
                      {v.name !== v.hosts?.[0] && <p className={muted}>{v.name}</p>}
                    </td>
                    <td className="max-w-48 break-all pr-4">
                      {account(r) || source[v.type ?? '']}
                      <p className={muted}>{methods[v.validation ?? '']}</p>
                    </td>
                    <td className="max-w-40 break-all pr-4">{v.issuer || '—'}</td>
                    <td className="whitespace-nowrap pr-4">
                      <Badge
                        tone={
                          status === '有效'
                            ? 'ok'
                            : status.includes('失败') || status === '已过期'
                              ? 'error'
                              : 'warn'
                        }
                      >
                        {status}
                      </Badge>
                      <div>
                        <button
                          type="button"
                          className={`${muted} hover:underline`}
                          onClick={() => detail(r.id, 'logs')}
                        >
                          日志
                        </button>
                      </div>
                    </td>
                    <td className="pr-3">
                      <Renewal item={r} />
                    </td>
                    <td className="whitespace-nowrap pr-3 tabular-nums">{v.expires || '—'}</td>
                    <td className="text-right">
                      <div className="flex justify-end">
                        <Button size="sm" variant="ghost" onClick={() => detail(r.id)}>
                          {r.tlsState === 'pendingDNS' ? '继续验证' : '详情'}
                        </Button>
                        <Button size="sm" variant="ghost" onClick={() => detail(r.id, 'deploy')}>
                          {stale.length ? `待同步 ${stale.length}` : `网站 ${linked.length}`}
                        </Button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : !certs.length ? (
        <EmptyState
          title="暂无独立证书"
          description="申请免费证书、上传已有证书或为内部网站签发自签证书。签发后可在多个网站中使用。"
        />
      ) : (
        <EmptyState title="未找到证书" description="请更换搜索内容或来源。" />
      )}
      {!!legacy.length && !type && (
        <section className="space-y-2">
          <h3 className="text-[13px] font-semibold">由网站托管</h3>
          {legacy
            .filter((r) => matches([r.spec.name, r.tlsHosts?.join(' ')].join(' ')))
            .map((r) => (
              <div
                key={r.id}
                className="flex flex-wrap items-center gap-3 border-t border-[var(--sm-hairline)] py-3 text-[13px]"
              >
                <div className="min-w-0 flex-1 break-all">
                  <p className="font-medium">{r.spec.name}</p>
                  <p className={muted}>{(r.tlsHosts ?? r.activeHosts)?.join('、')}</p>
                </div>
                <span className={muted}>
                  {r.activeTls === 'auto' ? 'Caddy 自动签发与续期' : tlsSummary(r)}
                </span>
                <Button variant="ghost" size="sm" onClick={() => openSite(r)}>
                  查看网站
                </Button>
                {r.tlsExpires && <RenewCertificate item={r} />}
              </div>
            ))}
        </section>
      )}
      {(mode === 'request' || mode === 'self') && (
        <CertificateRequest
          ca={mode === 'self'}
          items={items}
          apps={apps}
          close={close}
          done={(id) => detail(id)}
        />
      )}
      {mode === 'upload' && <UploadCertificate close={close} done={(id) => detail(id)} />}
      {(mode === 'accounts' || mode === 'ca') && (
        <AccountList ca={mode === 'ca'} items={items} close={close} />
      )}
      {mode === 'dns' && <DNSAccounts close={close} />}
      {active && (
        <CertificateDetail
          key={active.id}
          initial={mode}
          item={active}
          items={items}
          apps={apps}
          close={close}
          openSite={openSite}
        />
      )}
    </>
  );
}
