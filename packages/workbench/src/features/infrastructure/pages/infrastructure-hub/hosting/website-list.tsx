import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { field, muted } from '../apps/store';
import { engines, type Item, siteTypes, states, toOptions } from './hosting';
import { Operations, RenewCertificate, Status } from './operations';
import { tlsSummary } from './site-https';
import { expiryText, siteUrl, stream, usesAsset, type View, views } from './website-model';

interface Props {
  view: View;
  items: Item[];
  apps: AppStoreIndex;
  edit: (r: Item) => void;
  open: (r: Item) => void;
  create: () => void;
  device: string;
}
function summary(r: Item) {
  const s = r.spec;
  switch (s.kind) {
    case 'domain':
      return [
        s.registrar || '未登记注册商',
        s.provider || '手动解析',
        s.price ? `${s.price} ${s.currency}` : '',
      ];
    case 'gateway':
      return [engines[s.engine ?? ''], `HTTP ${s.port} / HTTPS ${s.httpsPort}`];
    case 'certificate':
      return [s.type === 'self' ? '自签证书' : '自有证书', s.hosts?.join('、')];
    default:
      return [
        s.format === 'zip' ? 'ZIP 压缩包' : 'HTML 网页',
        `版本 ${r.revision}`,
        new Date(r.updatedAt).toLocaleDateString(),
      ];
  }
}
export function WebsiteList({ view, items, apps, edit, open, create, device }: Props) {
  const [search, filter] = useState('');
  const [type, choose] = useState('');
  const [group, chooseGroup] = useState('');
  const [state, setState] = useState('');
  const website = view === 'sites';
  const { kind, empty, action } = views[view];
  const all = items.filter(
    (r) =>
      r.spec.kind === kind ||
      (view === 'certificates' &&
        r.spec.kind === 'site' &&
        (r.tlsExpires ||
          r.tlsState === 'failed' ||
          r.spec.tls === 'auto' ||
          r.spec.tls === 'acme')),
  );
  const rows = all.filter((r) => {
    const s = r.spec;
    return (
      (!device || (!website && view !== 'gateways') || device === s.deviceId) &&
      (!group || s.group === group) &&
      (!type || s.type === type) &&
      (!state || r.state === state) &&
      [s.name, s.note, s.hosts?.join(' '), r.tlsHosts?.join(' '), s.group, s.target]
        .join(' ')
        .toLowerCase()
        .includes(search.toLowerCase().trim())
    );
  });
  const groups = Array.from(new Set(all.map((r) => r.spec.group).filter(Boolean)));
  const cols =
    'grid gap-3 py-3 lg:grid-cols-[minmax(0,1.8fr)_minmax(0,0.7fr)_minmax(0,0.9fr)_minmax(0,0.8fr)_180px] items-center';
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="搜索"
          className={`${field} max-w-64`}
          type="search"
          placeholder={website ? '搜索网站、域名或地址' : '搜索名称或备注'}
          value={search}
          onChange={(e) => filter(e.target.value)}
        />
        {website && (
          <>
            <PopoverSelect
              ariaLabel="网站类型筛选"
              value={type}
              options={[{ id: '', label: '全部类型' }, ...toOptions(siteTypes)]}
              onChange={choose}
            />
            <PopoverSelect
              ariaLabel="网站状态筛选"
              value={state}
              options={[
                { id: '', label: '全部状态' },
                ...toOptions(states).filter((o) => all.some((r) => r.state === o.id)),
              ]}
              onChange={setState}
            />
            {!!groups.length && (
              <PopoverSelect
                ariaLabel="网站分组"
                value={group}
                options={[
                  { id: '', label: '全部分组' },
                  ...groups.map((g) => ({ id: g ?? '', label: g ?? '' })),
                ]}
                onChange={chooseGroup}
              />
            )}
          </>
        )}
        <span className={`${muted} ml-auto`}>共 {rows.length} 项</span>
      </div>
      {!rows.length ? (
        <EmptyState
          title={all.length ? '没有匹配的记录' : `尚未添加${views[view].label}`}
          description={all.length ? '请调整筛选条件。' : empty}
          action={
            <Button variant="secondary" onClick={create}>
              {action}
            </Button>
          }
        />
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {website && (
            <div className={`${cols} ${muted} hidden lg:grid`}>
              <span>网站 / 访问地址</span>
              <span>类型</span>
              <span>服务器</span>
              <span>状态</span>
              <span className="text-right">操作</span>
            </div>
          )}
          {rows.map((r) => {
            const s = r.spec;
            const host = apps.devices.find((d) => d.id === s.deviceId)?.name;
            if (view === 'certificates' && s.kind === 'site') {
              const expiry = r.tlsExpires && expiryText(r.tlsExpires.slice(0, 10));
              return (
                <div className="flex flex-wrap items-center gap-4 py-4 text-[13px]" key={r.id}>
                  <div className="min-w-0 flex-1">
                    <button
                      type="button"
                      className="break-all text-left font-semibold hover:underline"
                      onClick={() => open(r)}
                    >
                      {s.name}
                    </button>
                    <p className={`${muted} break-all`}>
                      {(r.tlsHosts?.length ? r.tlsHosts : s.hosts)?.join('、')}
                    </p>
                  </div>
                  <span
                    className={r.tlsState === 'failed' ? 'text-[var(--sm-tint-amber-fg)]' : muted}
                  >
                    {tlsSummary(r)}
                    {expiry && (
                      <span className="ml-2 text-[var(--sm-tint-amber-fg)]">{expiry}</span>
                    )}
                  </span>
                  <Button size="sm" variant="ghost" onClick={() => open(r)}>
                    查看网站
                  </Button>
                  {r.applied > 0 && r.tlsExpires && <RenewCertificate item={r} />}
                </div>
              );
            }
            const gw = items.find(
              (x) => x.spec.kind === 'gateway' && x.spec.deviceId === s.deviceId,
            );
            const url = siteUrl(s, gw?.spec);
            const links = website ? [] : items.filter((x) => usesAsset(x.spec, r.id, s));
            const expiry = s.expires && expiryText(s.expires);
            return (
              <div
                className={`${website ? cols : 'flex flex-wrap gap-4 py-4 items-center'} text-[13px]`}
                key={r.id}
              >
                <div className="min-w-0 flex-1">
                  <button
                    type="button"
                    className="break-all text-left font-semibold hover:underline"
                    onClick={() => open(r)}
                  >
                    {s.name}
                  </button>
                  {website ? (
                    <div className={`${muted} break-all`}>
                      {stream(s) ? (
                        `端口 ${s.port}`
                      ) : url && r.applied === r.revision && r.state === 'running' ? (
                        <a href={url} target="_blank" rel="noreferrer" className="hover:underline">
                          {url} ↗
                        </a>
                      ) : (
                        url
                      )}
                      {(s.hosts?.length ?? 0) > 1 && ` 等 ${s.hosts?.length} 个域名`}
                    </div>
                  ) : (
                    <p className={`${muted} break-all`}>{summary(r).filter(Boolean).join(' · ')}</p>
                  )}
                  {links.length > 0 && (
                    <div className={`${muted} flex flex-wrap items-center gap-x-2 gap-y-1 mt-1`}>
                      <span>关联网站</span>
                      {links.map((x) => (
                        <button
                          type="button"
                          key={x.id}
                          onClick={() => open(x)}
                          className="break-all text-[var(--sm-tint-indigo-fg)] hover:underline"
                        >
                          {x.spec.name}
                          {x.spec.hosts?.[0] && x.spec.hosts[0] !== x.spec.name
                            ? ` · ${x.spec.hosts[0]}`
                            : ''}
                        </button>
                      ))}
                    </div>
                  )}
                  {s.note && <p className={`${muted} truncate`}>{s.note}</p>}
                </div>
                {website && (
                  <div>
                    {siteTypes[s.type ?? '']}
                    <p className={muted}>{s.group}</p>
                  </div>
                )}
                {(website || view === 'gateways') && (
                  <span className="break-all">{host || '未绑定服务器'}</span>
                )}
                {s.expires && (
                  <span className={muted}>
                    {s.expires} 到期
                    {expiry && (
                      <span className="ml-2 text-[var(--sm-tint-amber-fg)]">{expiry}</span>
                    )}
                  </span>
                )}
                {(website || view === 'gateways') && (
                  <div>
                    <Status item={r} />
                    {website && r.tlsState === 'failed' && (
                      <p className="mt-1 text-xs text-[var(--sm-tint-amber-fg)]">{tlsSummary(r)}</p>
                    )}
                  </div>
                )}
                <Operations item={r} host={host} edit={() => edit(r)} />
              </div>
            );
          })}
        </div>
      )}
    </>
  );
}
