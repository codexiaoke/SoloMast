import { listServiceLinks, type ServiceLink } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { muted } from '../apps/store';
import { grid, Input, Pick, warn } from './fields';
import { type Item, problem, toOptions, useChange } from './hosting';

export function dnsOptions(items: ServiceLink[]) {
  return items.filter(
    (l) =>
      !l.projectId &&
      !l.environment &&
      !l.disabled &&
      ((l.provider === 'tencent' && ['dnspod', 'cloud'].includes(l.service)) ||
        (l.provider === 'cloudflare' && ['dns', 'cloud'].includes(l.service))) &&
      l.checks.some(
        (c) => c.state === 'ok' && c.capability === (l.provider === 'tencent' ? 'dnspod' : 'zones'),
      ),
  );
}
export function recordHost(name: string, zone: string) {
  const host = name.trim().toLowerCase().replace(/\.$/, '');
  return !host || host === '@' || host === zone
    ? zone
    : host.endsWith(`.${zone}`)
      ? host
      : `${host}.${zone}`;
}

export function useDNSLinks(enabled = true) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const links = useQuery({
    enabled,
    queryKey: [workspace.id, 'settings', 'vault', 'connections'],
    queryFn: ({ signal }) =>
      listServiceLinks({ client, path: { workspaceId: workspace.id }, signal }),
    gcTime: 0,
    retry: false,
  });
  const active = dnsOptions(links.error ? [] : (links.data?.items ?? []));
  return { links, active };
}
export function DNSDialog({ item, close }: { item: Item; close: () => void }) {
  const [type, setType] = useState('A');
  const [sub, setSub] = useState('@');
  const [value, setValue] = useState('');
  const [connection, setConnection] = useState('manual');
  const [copied, setCopied] = useState(false);
  const zone = item.spec.name;
  const host = recordHost(sub, zone);
  const target = value.trim().toLowerCase().replace(/\.$/, '');
  const name = host === zone ? '@' : host.slice(0, -zone.length - 1);
  const { links, active } = useDNSLinks();
  const selected = active.find((l) => l.id === connection);
  const publish = useChange();
  const lookup = useChange();
  function reset() {
    publish.reset();
    lookup.reset();
    setCopied(false);
  }
  const valid = target && (type !== 'CNAME' || name !== '@');
  const spec = { kind: 'domain', name: zone, hosts: [host], type, target };
  return (
    <Modal
      open
      title={`域名解析 · ${zone}`}
      onClose={() => {
        if (!publish.isPending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={publish.isPending} onClick={close}>
            关闭
          </Button>
          <Button
            variant="secondary"
            disabled={lookup.isPending || publish.isPending}
            onClick={() =>
              lookup.mutate({ action: 'dns', id: item.id, revision: item.revision, spec })
            }
          >
            {lookup.isPending ? '检查中…' : '检查解析'}
          </Button>
          {connection === 'manual' ? (
            <Button
              disabled={!valid}
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText([name, type, target].join('\t'));
                  setCopied(true);
                } catch {
                  setCopied(false);
                }
              }}
            >
              {copied ? '已复制' : '复制记录'}
            </Button>
          ) : (
            <Button
              disabled={!valid || !selected || publish.isPending || publish.isSuccess}
              onClick={() => {
                if (!selected) return;
                lookup.reset();
                publish.mutate({
                  action: 'dnsCreate',
                  id: item.id,
                  revision: item.revision,
                  connectionRevision: selected.revision,
                  spec: { ...spec, connectionId: selected.id },
                });
              }}
            >
              {publish.isPending ? '提交中…' : '确认添加记录'}
            </Button>
          )}
        </>
      }
    >
      <fieldset className={grid} disabled={publish.isPending} onChange={() => reset()}>
        <Pick
          wide
          label="配置方式"
          options={[
            { id: 'manual', label: '手动配置' },
            ...active.map((l) => ({
              id: l.id,
              label: `${l.name} · ${l.provider === 'tencent' ? 'DNSPod' : 'Cloudflare'}`,
            })),
          ]}
          value={connection}
          set={(s) => {
            reset();
            setConnection(s);
          }}
          hint={
            links.isLoading
              ? '正在读取服务连接…'
              : links.error
                ? '自动添加需要先解锁保险库。仍可使用手动配置。'
                : !active.length
                  ? '可在服务连接中心添加工作空间 DNS 账户并测试连接。'
                  : undefined
          }
        />
        <Input
          label="主机记录"
          value={sub}
          set={setSub}
          placeholder="例如 www"
          hint="根域名填 @，子域名填 www 或 api.dev。"
        />
        <Pick
          label="记录类型"
          options={toOptions({ A: 'A · IPv4', AAAA: 'AAAA · IPv6', CNAME: 'CNAME · 域名' })}
          value={type}
          set={(s) => {
            reset();
            setType(s);
            setValue('');
          }}
        />
        <Input
          wide
          label={type === 'CNAME' ? '目标域名' : '网关公网地址'}
          value={value}
          set={setValue}
          placeholder={
            type === 'CNAME' ? 'origin.example.com' : type === 'AAAA' ? '2001:db8::1' : '192.0.2.1'
          }
        />
      </fieldset>
      <div className="space-y-2 rounded-lg bg-[var(--sm-bg)] p-3 text-[13px]">
        <p className="sm-mono break-all">
          {host} · {type} → {target || '待填写'}
        </p>
        <p className={muted}>
          {type === 'CNAME' && name === '@'
            ? '请为 CNAME 指定子域名。'
            : connection === 'manual'
              ? '在 DNS 服务商处添加这条记录，再检查解析结果。'
              : '仅添加这条记录，已有同名冲突时停止。'}
        </p>
        {publish.data && (
          <p role="status">
            {publish.data.state === 'exists'
              ? '服务商已有相同记录。'
              : '服务商已受理，解析缓存更新需要时间。'}
          </p>
        )}
        {lookup.data && <p className="break-all">当前解析结果　{lookup.data.text}</p>}
        {(lookup.error || publish.error) && (
          <p className={warn} role="alert">
            {problem(lookup.error || publish.error)}
          </p>
        )}
      </div>
    </Modal>
  );
}
