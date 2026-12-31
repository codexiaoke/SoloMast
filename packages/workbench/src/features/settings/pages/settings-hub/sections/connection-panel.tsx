import type { ServiceLink, VaultInventory } from '@solomast/api-client';
import { useState } from 'react';
import { GlobeIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { expiration, providers, targetName } from '../catalog';
import { History, inputClass, muted, surface } from '../controls';
import { ConnectionDialog, services } from '../dialogs/connection-dialog';
import type { Vault } from '../use-vault';

interface PanelProps {
  vault: Vault;
  data: VaultInventory;
  adding: boolean;
  close: () => void;
}

const probes: Record<string, string> = {
  identity: '读取账户身份',
  zones: '列出站点',
  r2: '列出 R2 存储桶',
  cos: '列出 COS 存储桶',
  dnspod: '列出 DNSPod 域名',
};
const results: Record<string, string> = {
  ok: '已通过',
  denied: '权限不足',
  limited: '请求受限',
  unknown: '待核实',
  network: '网络异常',
  invalid: '凭证无效',
};
function status(link: ServiceLink, available: boolean) {
  if (link.disabled) return '已停用';
  if (!available) return '凭证不可用';
  if (!link.checked || !link.checks.length) return '待检测';
  return link.checks.every((c) => c.state === 'ok') ? '已通过' : '需要处理';
}
export function ConnectionPanel({ vault, data, adding, close }: PanelProps) {
  const [key, setKey] = useState('');
  const [filter, setFilter] = useState('');
  const [editing, setEditing] = useState(false);
  const [confirm, setConfirm] = useState<'disable' | 'remove'>();
  const records = vault.links.data?.items ?? [];
  const items = records.filter((x) =>
    [x.name, providers[x.provider], services[x.provider]?.[x.service]]
      .join(' ')
      .toLowerCase()
      .includes(filter.trim().toLowerCase()),
  );
  const item = items.find((i) => i.id === key) ?? items[0];
  const credentials = new Map(data.entries.map((i) => [i.id, i]));
  const secret = credentials.get(item?.secretId ?? '');
  const usable = (link: ServiceLink) => {
    const i = credentials.get(link.secretId);
    return !!i?.canUse && !i.disabled && !i.trashed && expiration(i) !== '已过期';
  };
  const available = !!item && usable(item);
  const label = (link: ServiceLink) => services[link.provider]?.[link.service];
  const action = (verb: 'check' | 'enable' | 'disable' | 'remove') => {
    if (!item) return;
    void vault
      .link({ action: verb, id: item.id, revision: item.revision }, () => {
        setConfirm(undefined);
        if (verb === 'remove') setKey('');
      })
      .catch((e) => {
        setConfirm(undefined);
        vault.report(e);
      });
  };
  const cancel = () => {
    close();
    setEditing(false);
  };
  return (
    <>
      {vault.links.isError ? (
        <div>
          无法读取服务连接。
          <Button variant="secondary" onClick={() => void vault.links.refetch()}>
            重试
          </Button>
        </div>
      ) : vault.links.isLoading ? (
        <ListRowsSkeleton />
      ) : !records.length ? (
        <div
          className={`${surface} flex min-h-80 flex-col items-center justify-center gap-3 px-6 text-center`}
        >
          <span className="rounded-xl bg-[var(--sm-tint-indigo-bg)] p-3 text-[var(--sm-tint-indigo-fg)]">
            <GlobeIcon size={22} />
          </span>
          <h2 className="text-[16px] font-semibold">还没有服务连接</h2>
          <p className={muted}>
            可以接入腾讯云、Cloudflare 或 GitHub，也可以单独连接 DNS 或对象存储。
          </p>
        </div>
      ) : (
        <div className={`${surface} grid min-w-0 md:grid-cols-[minmax(255px,38%)_minmax(0,1fr)]`}>
          <div className="min-w-0 space-y-2 border-[var(--sm-hairline)] border-b p-3 md:border-r md:border-b-0">
            <input
              className={inputClass}
              aria-label="搜索连接"
              type="search"
              placeholder="搜索名称、服务商或服务"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            {items.map((i) => (
              <button
                key={i.id}
                type="button"
                className="flex w-full items-center gap-2 rounded-lg p-3 text-left hover:bg-[var(--sm-bg-hover)] aria-pressed:bg-[var(--sm-bg-selected)]"
                aria-pressed={i.id === item?.id}
                onClick={() => setKey(i.id)}
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] font-medium">{i.name}</span>
                  <span className={`${muted} block truncate`}>
                    {providers[i.provider]} · {label(i)}
                  </span>
                </span>
                <span className={muted}>{status(i, usable(i))}</span>
              </button>
            ))}
          </div>
          {item ? (
            <section className="min-w-0 space-y-5 p-5 text-[13px]">
              <header className="flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <h2 className="break-all text-[16px] font-semibold">{item.name}</h2>
                  <p className={muted}>
                    {providers[item.provider]} · {label(item)}
                  </p>
                </div>
                <Button
                  disabled={!available || vault.busy}
                  onClick={() => action(item.disabled ? 'enable' : 'check')}
                >
                  {vault.busy ? '处理中…' : item.disabled ? '启用并检测' : '检测连接'}
                </Button>
              </header>
              <dl className="grid grid-cols-[auto_1fr] gap-x-5 gap-y-3 break-all [&>dt]:text-[var(--sm-text-muted)]">
                <dt>使用范围</dt>
                <dd>
                  {targetName(data, item.projectId, item.environment) || '当前空间，不限定项目'}
                </dd>
                <dt>使用凭证</dt>
                <dd>
                  {secret?.name ?? '不可访问'}
                  {!available ? ' · 不可用，请检查有效期或授权' : ''}
                </dd>
                {item.target && (
                  <>
                    <dt>账户 ID</dt>
                    <dd>{item.target}</dd>
                  </>
                )}
                <dt>最近检测</dt>
                <dd>
                  {item.checked ? new Date(item.checked).toLocaleString('zh-CN') : '无有效检测记录'}
                </dd>
              </dl>
              <div className="space-y-2.5 rounded-lg bg-[var(--sm-bg-well)] p-4">
                <h3 className="font-medium">连接检测 · {status(item, available)}</h3>
                {available &&
                  item.checks.map((c) => (
                    <div className="flex justify-between gap-3" key={c.capability}>
                      <span>{probes[c.capability]}</span>
                      <span
                        className={
                          c.state === 'ok'
                            ? 'text-[var(--sm-tint-emerald-fg)]'
                            : 'text-[var(--sm-tint-amber-fg)]'
                        }
                      >
                        {results[c.state]}
                      </span>
                    </div>
                  ))}
                <p className={muted}>只检测读取能力，写入和删除权限待核实。</p>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button variant="secondary" onClick={() => setEditing(true)}>
                  编辑连接
                </Button>
                {!item.disabled && (
                  <Button variant="ghost" onClick={() => setConfirm('disable')}>
                    停用
                  </Button>
                )}
                <Button variant="ghost" onClick={() => setConfirm('remove')}>
                  移除
                </Button>
              </div>
              <History history={item.history} />
            </section>
          ) : (
            <p className={`${muted} p-6`}>没有匹配的连接</p>
          )}
        </div>
      )}
      {(editing || adding) && (
        <ConnectionDialog
          item={editing ? item : undefined}
          vault={vault}
          data={data}
          done={(id) => {
            setKey(id);
            setFilter('');
            cancel();
          }}
          close={cancel}
        />
      )}
      {confirm && item && (
        <Modal
          open
          title={confirm === 'disable' ? '停用连接' : '移除连接'}
          onClose={() => setConfirm(undefined)}
          footer={
            <>
              <Button variant="secondary" onClick={() => setConfirm(undefined)}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                disabled={vault.busy}
                onClick={() => action(confirm)}
              >
                确认{confirm === 'disable' ? '停用' : '移除'}
              </Button>
            </>
          }
        >
          <p className="text-[13px]">
            「{item.name}」将无法继续调用。保险库中的凭证和服务商处的资源都会保留。
          </p>
        </Modal>
      )}
    </>
  );
}
