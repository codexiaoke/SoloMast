import type { AppStoreIndex } from '@solomast/api-client';
import { useState } from 'react';
import { createPortal } from 'react-dom';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import { muted } from '../apps/store';
import { AccountFields, accountError, accountSpec } from './certificate-accounts';
import { algorithms, hostList, orderError } from './certificate-model';
import { useDNSLinks } from './dns-dialog';
import { Field, grid, Input, line, Pick, Toggle, warn } from './fields';
import { type Item, problem, resourceOptions, type Spec, toOptions, useChange } from './hosting';

interface Props {
  items: Item[];
  apps: AppStoreIndex;
  close: () => void;
  done: (id: string, state: string) => void;
  hosts?: string[];
  device?: string;
  ca?: boolean;
}

export function CertificateRequest({ items, apps, close, done, hosts, device, ca = false }: Props) {
  const accounts = items.filter((r) => r.spec.kind === (ca ? 'authority' : 'acmeAccount'));
  const [account, choose] = useState(accounts[0]?.id ?? '');
  const [newAccount, setAccount] = useState(() => accountSpec(ca));
  const [name, setName] = useState('');
  const [primary, setPrimary] = useState(hosts?.[0] ?? '');
  const [other, setOther] = useState(hosts?.slice(1).join('\n') ?? '');
  const [site, select] = useState('');
  const [algorithm, setAlgo] = useState('ec256');
  const [method, chooseMethod] = useState('http');
  const [zone, setZone] = useState('');
  const [link, setLink] = useState('');
  const [renew, setRenew] = useState(true);
  const [error, fail] = useState('');
  const sites = items.filter((r) => r.spec.kind === 'site' && r.spec.hosts?.length);
  const gateways = items.filter(
    (r) =>
      r.spec.kind === 'gateway' &&
      r.state === 'running' &&
      r.applied === r.revision &&
      r.spec.engine !== 'caddy' &&
      r.spec.port === 80,
  );
  const [gateway, chooseGateway] = useState(device ?? gateways[0]?.spec.deviceId ?? '');
  const { links, active } = useDNSLinks(!ca && method === 'dns');
  const connection = active.find((l) => l.id === link);
  const save = useChange();
  const issue = useChange();
  const pending = save.isPending || issue.isPending;
  const names = hostList(`${primary} ${other}`);
  const [saved, remember] = useState('');
  const label = ca ? '签发证书' : '提交申请';
  async function submit() {
    fail('');
    if (saved) {
      await request(saved);
      return;
    }
    if (!primary.trim()) return fail('请填写主域名。');
    const invalid = orderError(names, ca ? '' : method) || (!account && accountError(newAccount));
    if (invalid) return fail(invalid);
    if (!ca && method === 'http' && !gateways.some((r) => r.spec.deviceId === gateway))
      return fail('请选择已启用且监听 80 端口的网关。');
    const dnsZone = zone.trim().toLowerCase().replace(/\.$/, '');
    if (
      !ca &&
      method === 'dns' &&
      (!connection || !dnsZone || names.some((n) => n !== dnsZone && !n.endsWith(`.${dnsZone}`)))
    )
      return fail('请选择 DNS 账户，并填写覆盖全部域名的解析区域。');
    let accountId = account;
    if (!accountId) {
      const created = await save.mutateAsync({ action: 'save', spec: newAccount });
      accountId = created.id;
      choose(accountId);
    }
    const spec: Spec = {
      kind: 'certificate',
      name: name.trim() || names[0] || '',
      hosts: names,
      algorithm,
      ...(ca
        ? { type: 'ca', authorityId: accountId }
        : {
            type: 'acme',
            accountId,
            validation: method,
            autoRenew: method !== 'manual' && renew,
            validationDeviceId: method === 'http' ? gateway : undefined,
            ...(method === 'dns'
              ? { dnsZone, connectionId: connection?.id, connectionRevision: connection?.revision }
              : {}),
          }),
    };
    const result = await save.mutateAsync({ action: 'save', spec });
    if (ca) {
      done(result.id, result.state);
      return;
    }
    remember(result.id);
    await request(result.id);
  }
  async function request(id: string) {
    const result = await issue.mutateAsync({ action: 'issue', id, revision: 1 });
    done(id, result.state);
  }
  const accountLabel = ca ? '签发机构' : 'ACME 账户';
  return createPortal(
    <Drawer
      open
      title={ca ? '签发自签证书' : '申请证书'}
      subtitle={ca ? '本地 CA · 有效期一年' : 'Let’s Encrypt · 免费证书'}
      className="[--sm-drawer-w:620px]"
      onClose={() => {
        if (!pending) close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={pending} onClick={close}>
            {saved ? '关闭' : '取消'}
          </Button>
          <Button disabled={pending} onClick={() => void submit().catch(() => {})}>
            {pending ? '正在处理…' : saved ? '重新申请' : label}
          </Button>
        </>
      }
    >
      <fieldset disabled={pending || !!saved} className="min-w-0 space-y-5 text-[13px]">
        <div className={grid}>
          {!hosts && sites.length > 0 && (
            <Pick
              wide
              label="从网站导入域名"
              value={site}
              options={[
                { id: '', label: '手动填写' },
                ...sites.map((r) => ({
                  id: r.id,
                  label: r.spec.name,
                  description: r.spec.hosts?.join('、'),
                })),
              ]}
              set={(id) => {
                const v = sites.find((r) => r.id === id)?.spec;
                select(id);
                setPrimary(v?.hosts?.[0] ?? '');
                setOther(v?.hosts?.slice(1).join('\n') ?? '');
                if (v?.deviceId) chooseGateway(v.deviceId);
              }}
            />
          )}
          {hosts ? (
            <Field wide label={`一张证书覆盖 ${names.length} 个域名`}>
              <p className="break-all">{names.join('、')}</p>
            </Field>
          ) : (
            <>
              <Input
                label="主域名"
                wide
                value={primary}
                set={(value) => {
                  select('');
                  setPrimary(value);
                }}
                placeholder="example.com"
              />
              <Input
                wide
                area
                label="其他域名"
                value={other}
                set={(value) => {
                  select('');
                  setOther(value);
                }}
                placeholder="www.example.com"
                hint="选填，每行一个。泛域名可填 *.example.com。"
              />
            </>
          )}
          <Input
            label="证书名称"
            value={name}
            set={setName}
            placeholder={primary || '默认使用主域名'}
          />
          <Pick
            label="证书密钥算法"
            value={algorithm}
            set={setAlgo}
            options={toOptions(algorithms)}
          />
        </div>
        <div className={`${line} space-y-4`}>
          {accounts.length > 0 ? (
            <Pick
              label={accountLabel}
              value={account}
              set={choose}
              options={[
                ...resourceOptions(accounts),
                { id: '', label: ca ? '新建本地 CA' : '新建 ACME 账户' },
              ]}
            />
          ) : (
            <h3 className="font-semibold">{accountLabel}</h3>
          )}
          {!account && <AccountFields v={newAccount} set={setAccount} />}
        </div>
        {!ca && (
          <div className={`${line} space-y-4`}>
            <Field label="验证方式">
              <SegmentedControl
                ariaLabel="验证方式"
                value={method}
                options={[
                  { id: 'http', label: 'HTTP' },
                  { id: 'dns', label: 'DNS 自动解析' },
                  { id: 'manual', label: 'DNS 手动解析' },
                ]}
                onChange={chooseMethod}
              />
            </Field>
            {method === 'http' ? (
              <Pick
                label="验证服务器"
                value={gateway}
                set={chooseGateway}
                options={gateways.map((g) => ({
                  id: g.spec.deviceId ?? '',
                  label: apps.devices.find((d) => d.id === g.spec.deviceId)?.name || g.spec.name,
                  description: g.spec.name,
                }))}
                hint={
                  gateways.length
                    ? '所有域名需解析到此服务器，且公网可访问 80 端口。不支持泛域名。'
                    : '请先启用监听 80 端口的 OpenResty 或 Nginx 网关，也可以改用 DNS 验证。'
                }
              />
            ) : method === 'dns' ? (
              <div className={grid}>
                <Pick
                  label="DNS 账户"
                  value={link}
                  set={setLink}
                  options={active.map((l) => ({ id: l.id, label: l.name }))}
                  hint={
                    links.error
                      ? '请先在密钥管理中解锁保险库。'
                      : !active.length && !links.isLoading
                        ? '请在服务连接中添加并验证 DNS 账户。'
                        : '自动添加和清理本次验证的 TXT 记录。'
                  }
                />
                <Input
                  label="解析区域"
                  placeholder="example.com"
                  value={zone}
                  set={setZone}
                  hint="填写 DNS 服务商管理的根域名。"
                />
              </div>
            ) : (
              <p className={muted}>
                提交后将生成 TXT 记录。请在 DNS
                服务商处添加记录，再回来验证。每次续签都需要手动验证。
              </p>
            )}
            {method !== 'manual' && <Toggle label="自动续签" value={renew} set={setRenew} />}
          </div>
        )}
      </fieldset>
      {(error || save.error || issue.error) && (
        <p role="alert" className={warn}>
          {error || problem(issue.error || save.error)}
          {issue.error ? ' 申请已保存，可在证书列表中重试。' : ''}
        </p>
      )}
    </Drawer>,
    document.body,
  );
}
