import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer, Modal } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { EditCertificate, UploadCertificate } from './certificate-material';
import {
  bindings,
  certificateState,
  downloadPEM,
  events,
  methods,
  source,
} from './certificate-model';
import { TXTRecords } from './certificate-txt';
import { line, warn } from './fields';
import { type Item, problem, useChange, useRead } from './hosting';

function EventList({ rows }: { rows?: string[] }) {
  return rows?.length ? (
    <ol className="divide-y divide-[var(--sm-hairline)]">
      {rows.map((entry, i) => {
        const [time = '', code = ''] = entry.split(' ');
        return (
          <li key={entry + String(i)} className="flex flex-wrap gap-x-4 py-3">
            <time className={muted}>{new Date(time).toLocaleString()}</time>
            {events[code] ?? code}
          </li>
        );
      })}
    </ol>
  ) : (
    <p className={muted}>暂无记录</p>
  );
}
export function CertificateDetail({
  item,
  items,
  apps,
  close,
  initial = 'info',
  openSite,
}: {
  item: Item;
  items: Item[];
  apps: AppStoreIndex;
  close: () => void;
  initial?: string;
  openSite: (r: Item) => void;
}) {
  const [tab, setTab] = useState(initial);
  const [mode, setMode] = useState('');
  const [message, show] = useState('');
  const change = useChange();
  const v = item.spec;
  const refs = bindings(items, item.id);
  const live = refs.filter((r) => r.activeCertificateId === item.id);
  const read = useRead(item, 'detail', !!v.expires && tab === 'info');
  const pem = read.data?.history[0]?.spec.pem;
  const busy = change.isPending || item.state === 'busy';
  const pending = item.tlsState === 'pendingDNS';
  const acme = v.type === 'acme';
  const info = [
    ['状态', certificateState(item)],
    ['主域名', v.hosts?.[0]],
    ['其他域名', v.hosts?.slice(1).join('、')],
    ['来源', source[v.type ?? '']],
    ['签发机构', v.issuer],
    ['有效期至', v.expires],
    ['ACME 账户', items.find((r) => r.id === v.accountId)?.spec.name],
    ['验证方式', methods[v.validation ?? '']],
    ['解析区域', v.dnsZone],
    ['自动续签', acme ? (v.autoRenew ? '已开启' : '已关闭') : ''],
    ['下次尝试', item.renewAt && new Date(item.renewAt).toLocaleString()],
    ['SHA-256 指纹', v.fingerprint],
    ['备注', v.note],
  ];
  function run(action: 'remove' | 'issue' | 'renew' | 'verify' | 'deployCertificate') {
    show('');
    setMode('');
    change.mutate(
      { id: item.id, revision: item.revision, action },
      {
        onSuccess: (res) => {
          if (action === 'remove') {
            close();
            return;
          }
          if (res.state === 'pendingDNS') {
            setTab('info');
            return;
          }
          show(
            res.state === 'partial'
              ? '部分网站部署失败，请查看部署记录。'
              : res.state === 'deployed'
                ? '已同步线上网站。'
                : '证书已签发。',
          );
          if (res.state === 'partial') setTab('deploy');
        },
      },
    );
  }
  return (
    <Drawer
      open
      title={v.name}
      subtitle={`证书详情 · 版本 ${item.revision}`}
      onClose={() => {
        if (!change.isPending) close();
      }}
      className="[--sm-drawer-w:650px]"
      footer={
        <div className="flex w-full flex-wrap items-center gap-2">
          <Button
            variant="danger-outline"
            disabled={busy || !!refs.length}
            title={refs.length ? '请先解除网站及草稿引用' : undefined}
            onClick={() => setMode('delete')}
          >
            删除
          </Button>
          <Button variant="ghost" disabled={busy} onClick={() => setMode('edit')}>
            编辑
          </Button>
          <div className="flex-1" />
          {tab === 'info' && pem && (
            <Button variant="secondary" onClick={() => downloadPEM(v.name, pem)}>
              下载证书链
            </Button>
          )}
          {tab === 'deploy' && live.length > 0 && v.expires ? (
            <Button disabled={busy} onClick={() => run('deployCertificate')}>
              同步到线上网站
            </Button>
          ) : acme ? (
            <Button
              disabled={busy}
              onClick={() =>
                pending ? run('verify') : v.expires ? setMode('renew') : run('issue')
              }
            >
              {busy ? '处理中…' : pending ? '验证并签发' : v.expires ? '立即续签' : '重新申请'}
            </Button>
          ) : (
            <Button disabled={busy} onClick={() => setMode('replace')}>
              更换证书
            </Button>
          )}
        </div>
      }
    >
      <SegmentedControl
        ariaLabel="证书信息"
        value={tab}
        onChange={setTab}
        options={[
          { id: 'info', label: '基本信息' },
          { id: 'deploy', label: `关联网站 (${refs.length})` },
          { id: 'logs', label: '申请日志' },
        ]}
      />
      <div className="space-y-4 text-[13px]">
        {change.error && (
          <p className={warn} role="alert">
            {problem(change.error)}
          </p>
        )}
        {message && <p role="status">{message}</p>}
        {tab === 'info' ? (
          <>
            {pending && <TXTRecords rows={item.challenges ?? []} />}
            <dl className="divide-y divide-[var(--sm-hairline)]">
              {info.map(
                ([key, value]) =>
                  value && (
                    <div key={key} className="grid grid-cols-[7rem_1fr] gap-2 py-3">
                      <dt className={muted}>{key}</dt>
                      <dd className="break-all">{value}</dd>
                    </div>
                  ),
              )}
            </dl>
            {read.error && <p className={warn}>{problem(read.error)}</p>}
          </>
        ) : tab === 'logs' ? (
          <EventList rows={item.events} />
        ) : (
          <>
            <p className={muted}>
              {refs.length
                ? '仅同步线上版本的证书，未发布的网站配置保持不变。'
                : '暂无关联网站。在网站的 HTTPS 设置中选择此证书。'}
            </p>
            {refs.map((r) => {
              const installed = r.activeCertificateId === item.id;
              const current =
                installed && v.fingerprint && v.fingerprint === r.installedFingerprint;
              const failed = r.events?.[0]?.endsWith(' deployFailed');
              return (
                <div key={r.id} className={`${line} space-y-2`}>
                  <div className="flex items-center justify-between gap-2">
                    <button
                      type="button"
                      className="break-all font-semibold hover:underline"
                      onClick={() => openSite(r)}
                    >
                      {r.spec.name}
                    </button>
                    <span className={current ? muted : warn}>
                      {!installed ? '仅草稿' : current ? '已同步' : failed ? '部署失败' : '待同步'}
                    </span>
                  </div>
                  <p className={muted}>
                    {apps.devices.find(
                      (d) => d.id === (installed ? r.activeDeviceId : r.spec.deviceId),
                    )?.name || '未指定服务器'}{' '}
                    · {(installed ? r.activeHosts : r.spec.hosts)?.join('、')}
                  </p>
                  {installed && (
                    <>
                      <p className={muted}>
                        线上版本 {r.applied} · 已安装指纹{' '}
                        {r.installedFingerprint?.slice(0, 16) || '未记录'}
                      </p>
                      <EventList rows={r.events?.slice(0, 1)} />
                    </>
                  )}
                </div>
              );
            })}
          </>
        )}
      </div>
      {mode === 'edit' && <EditCertificate item={item} items={items} close={() => setMode('')} />}
      {mode === 'replace' && (
        <UploadCertificate
          item={item}
          close={() => setMode('')}
          done={() => {
            setMode('');
            setTab('deploy');
          }}
        />
      )}
      {(mode === 'delete' || mode === 'renew') && (
        <Modal
          open
          title={mode === 'delete' ? '删除证书' : '立即续签'}
          onClose={() => setMode('')}
          footer={
            <>
              <Button variant="ghost" onClick={() => setMode('')}>
                取消
              </Button>
              <Button
                variant={mode === 'delete' ? 'danger-outline' : 'primary'}
                onClick={() => run(mode === 'delete' ? 'remove' : 'renew')}
              >
                确认{mode === 'delete' ? '删除' : '续签'}
              </Button>
            </>
          }
        >
          {mode === 'delete'
            ? `将移除证书「${v.name}」。`
            : `为 ${v.hosts?.join('、')} 重新签发证书。签发成功后将同步到 ${live.length} 个线上网站。`}
        </Modal>
      )}
    </Drawer>
  );
}
