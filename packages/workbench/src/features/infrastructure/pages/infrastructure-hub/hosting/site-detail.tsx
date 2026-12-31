import type { AppStoreIndex } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { TemplateCode } from '../apps/template-code';
import { warn } from './fields';
import { engines, type Item, problem, siteTypes, useRead } from './hosting';
import { Operations, Status } from './operations';
import { tlsSummary } from './site-https';
import { siteUrl, stream } from './website-model';

export function SiteDetail({
  item,
  items,
  apps,
  edit,
  https,
  back,
}: {
  item: Item;
  items: Item[];
  apps: AppStoreIndex;
  edit: () => void;
  https: () => void;
  back: () => void;
}) {
  const navigate = useNavigate();
  const v = item.spec;
  const gw = items.find((r) => r.spec.kind === 'gateway' && r.spec.deviceId === v.deviceId);
  const cert = items.find((r) => r.id === v.certificateId);
  const host = apps.devices.find((d) => d.id === v.deviceId);
  const [tab, setTab] = useState('info');
  const inspect = useRead(
    item,
    tab === 'logs' ? 'logs' : tab === 'dns' ? 'dns' : 'preview',
    tab !== 'info' && tab !== 'https',
  );
  const rows = [
    ['服务器', host?.name || '未绑定'],
    ['网关', engines[gw?.spec.engine ?? ''] ?? '未设置'],
    ['网站类型', siteTypes[v.type ?? '']],
    ['分组', v.group ?? '—'],
    ['配置版本', `当前 v${item.revision} · ${item.applied ? `生效 v${item.applied}` : '未发布'}`],
    ['最后修改', `${item.author} · ${new Date(item.updatedAt).toLocaleString()}`],
    ['HTTPS', cert ? `${cert.spec.name} · ${cert.spec.expires} 到期` : tlsSummary(item)],
    ['访问范围', [v.username ? '密码访问' : '', v.allow].filter(Boolean).join(' · ') || '公开'],
    ['备注', v.note],
  ];
  const target =
    v.target ||
    v.directory ||
    v.backends?.join('、') ||
    (v.format === 'zip' ? 'ZIP 文件' : '静态网页');
  const enabled = item.applied === item.revision && item.state === 'running';
  return (
    <PageShell title={v.name} actions={<Operations item={item} host={host?.name} edit={edit} />}>
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="ghost" onClick={back}>
          ← 网站列表
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() =>
            void navigate({ to: '/infrastructure', search: { tab: 'topology', resource: item.id } })
          }
        >
          资源拓扑
        </Button>
        <Status item={item} />
        {host && !host.online && <span className={warn}>服务器离线，显示上次状态</span>}
      </div>
      <SegmentedControl
        ariaLabel="网站详情"
        value={tab}
        onChange={setTab}
        className="self-start"
        options={[
          { id: 'info', label: '概览' },
          ...(!stream(v)
            ? [
                { id: 'dns', label: '域名解析' },
                { id: 'https', label: 'HTTPS' },
              ]
            : []),
          { id: 'preview', label: '配置预览' },
          ...(item.applied ? [{ id: 'logs', label: '访问日志' }] : []),
        ]}
      />
      {tab === 'info' ? (
        <div className="grid items-start gap-8 text-[13px] md:grid-cols-[1fr_1.4fr]">
          <dl className="divide-y divide-[var(--sm-hairline)]">
            {rows.map(
              ([key, value]) =>
                value && (
                  <div key={key} className="grid grid-cols-[90px_minmax(0,1fr)] py-3">
                    <dt className={muted}>{key}</dt>
                    <dd className="break-all">{value}</dd>
                  </div>
                ),
            )}
          </dl>
          <div className="min-w-0 space-y-3">
            {!stream(v) && (
              <>
                <h2 className="font-medium">访问地址</h2>
                {v.hosts?.map((h) => {
                  const url = siteUrl({ ...v, hosts: [h] }, gw?.spec);
                  return (
                    <div key={h} className="break-all">
                      {enabled ? (
                        <a
                          className="text-[var(--sm-tint-indigo-fg)] hover:underline"
                          href={url}
                          rel="noreferrer"
                          target="_blank"
                        >
                          {url} ↗
                        </a>
                      ) : (
                        url
                      )}
                    </div>
                  );
                })}
              </>
            )}
            <h2 className="border-t border-[var(--sm-hairline)] pt-4 font-medium">路由规则</h2>
            {[
              { path: stream(v) ? String(v.port) : '/', target, strip: false },
              ...(v.routes ?? []),
            ].map((r) => (
              <div
                key={r.path}
                className="grid grid-cols-[80px_20px_minmax(0,1fr)] gap-1 break-all"
              >
                <span className="sm-mono">{r.path}</span>
                <span>→</span>
                <span>
                  {r.target}
                  {r.strip ? ' · 去掉前缀' : ''}
                </span>
              </div>
            ))}
          </div>
        </div>
      ) : tab === 'https' ? (
        <div className="space-y-4 text-[13px]">
          <div className="flex items-center justify-between gap-4">
            <h3 className="font-semibold">HTTPS 设置</h3>
            <Button variant="secondary" onClick={https}>
              配置 HTTPS
            </Button>
          </div>
          {item.revision !== item.applied && <p className={warn}>以下为保存的配置，发布后生效。</p>}
          <dl className="divide-y divide-[var(--sm-hairline)]">
            {[
              ['证书', cert ? `${cert.spec.name} · ${cert.spec.expires} 到期` : tlsSummary(item)],
              ['覆盖域名', cert?.spec.hosts?.join('、')],
              ['HTTPS 端口', gw?.spec.httpsPort],
              ['HTTP 跳转', v.tls && v.tls !== 'off' && v.forceHttps ? '开启' : '关闭'],
              [
                'TLS 协议',
                v.tlsPolicy === 'modern'
                  ? '仅 TLS 1.3'
                  : v.tlsPolicy === 'compatible'
                    ? 'TLS 1.2 和 1.3'
                    : '跟随网关',
              ],
              ['HSTS', v.hsts ? (v.hstsSubdomains ? '包括子域名' : '开启') : '关闭'],
              [
                'HTTP/3',
                gw?.spec.engine === 'caddy' ? 'Caddy 自动管理' : v.http3 ? '开启' : '关闭',
              ],
            ].map(
              ([key, text]) =>
                text && (
                  <div key={key} className="grid grid-cols-[8rem_1fr] gap-3 py-3">
                    <dt className={muted}>{key}</dt>
                    <dd className="break-all">{text}</dd>
                  </div>
                ),
            )}
          </dl>
        </div>
      ) : inspect.error ? (
        <p className={warn}>{problem(inspect.error)}</p>
      ) : !inspect.data ? (
        <p className={muted}>正在读取…</p>
      ) : tab === 'preview' ? (
        <TemplateCode
          label="网站配置"
          filename={gw?.spec.engine === 'caddy' ? 'Caddyfile' : 'site.conf'}
          value={inspect.data.text}
        />
      ) : (
        <>
          <Button
            className="self-start"
            size="sm"
            variant="secondary"
            disabled={inspect.isFetching}
            onClick={() => void inspect.refetch()}
          >
            重新读取
          </Button>
          <pre className="sm-mono overflow-auto whitespace-pre-wrap break-all text-xs">
            {inspect.data.text || '暂无记录'}
          </pre>
        </>
      )}
    </PageShell>
  );
}
