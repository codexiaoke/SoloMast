import type { ServiceLink, VaultInventory } from '@solomast/api-client';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { expiration, providers, scopeName } from '../catalog';
import { Choice, inputClass, muted, personal, type Target, TargetFields } from '../controls';
import { type Vault, vaultError } from '../use-vault';
import { EntryDialog } from './entry-dialog';

export const services: Record<string, Record<string, string>> = {
  tencent: {
    cloud: '统一云账户 · DNSPod 与 COS',
    dnspod: '独立服务 · DNSPod',
    cos: '独立服务 · COS',
  },
  cloudflare: { cloud: '统一云账户 · DNS 与 R2', dns: '独立服务 · DNS', r2: '独立服务 · R2' },
  github: { repos: '独立服务 · GitHub 账户' },
};

interface Props {
  vault: Vault;
  data: VaultInventory;
  item?: ServiceLink;
  done: (id: string) => void;
  close: () => void;
}

export function ConnectionDialog({ vault, data, item, done, close }: Props) {
  const [provider, setProvider] = useState(item?.provider ?? 'tencent');
  const [service, setService] = useState(item?.service ?? 'cloud');
  const [name, setName] = useState(item?.name ?? '');
  const [target, setTarget] = useState(item?.target ?? '');
  const [credential, setCredential] = useState(item?.secretId ?? '');
  const [binding, setBinding] = useState<Target>({
    ...personal,
    projectId: item?.projectId ?? '',
    environment: item?.environment ?? '',
  });
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');
  const eligible = data.entries.filter(
    (i) =>
      i.provider === provider &&
      i.canUse &&
      !i.disabled &&
      !i.trashed &&
      expiration(i) !== '已过期',
  );
  const selected = eligible.find((i) => i.id === credential);
  const needsTarget = provider === 'cloudflare' && service !== 'dns';
  const projectId = selected?.projectId || binding.projectId;
  const environment = selected?.environment || binding.environment;
  const save = () => {
    if (!selected) {
      setError('请选择可用凭证或新建凭证。');
      return;
    }
    if (!name.trim()) {
      setError('请填写连接名称。');
      return;
    }
    if (needsTarget && !/^[0-9a-f]{32}$/i.test(target)) {
      setError('请输入 32 位 Cloudflare 账户 ID。');
      return;
    }
    void vault
      .link(
        {
          action: 'save',
          id: item?.id,
          revision: item?.revision,
          name: name.trim(),
          secretId: selected.id,
          service,
          projectId,
          environment,
          target: needsTarget ? target : '',
        },
        done,
      )
      .catch((e) => setError(vaultError(e)));
  };
  if (creating)
    return (
      <EntryDialog
        vault={vault}
        data={data}
        provider={provider}
        done={(id) => {
          setCredential(id);
          setBinding(personal);
          setCreating(false);
          setError('');
        }}
        close={() => setCreating(false)}
      />
    );
  return (
    <Modal
      open
      title={item ? '编辑连接' : '添加连接'}
      onClose={close}
      footer={
        <>
          <Button variant="secondary" onClick={close}>
            取消
          </Button>
          <Button type="submit" form="vault-connection" disabled={vault.busy}>
            保存连接
          </Button>
        </>
      }
    >
      <form
        id="vault-connection"
        className="space-y-4 text-[13px]"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <Choice
          title="服务商"
          value={provider}
          options={providers}
          onChange={(p) => {
            setProvider(p);
            setService(p === 'github' ? 'repos' : 'cloud');
            setTarget('');
            setCredential('');
            setBinding(personal);
            setError('');
          }}
        />
        <Choice
          title="接入方式"
          value={service}
          options={services[provider] ?? {}}
          onChange={setService}
        />
        <label className="block">
          连接名称
          <input
            className={inputClass}
            placeholder={`${providers[provider]} · 个人账户`}
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            maxLength={80}
          />
        </label>
        {needsTarget && (
          <label className="block">
            Cloudflare 账户 ID
            <input
              required
              className={inputClass}
              placeholder="R2 所属账户的 32 位 ID"
              value={target}
              onChange={(e) => setTarget(e.target.value.trim())}
            />
          </label>
        )}
        <div className="space-y-2 rounded-lg bg-[var(--sm-bg-well)] p-3.5">
          <Choice
            title="服务凭证"
            value={selected?.id ?? ''}
            options={{
              '': eligible.length ? '请选择凭证' : '暂无可用凭证',
              ...Object.fromEntries(
                eligible.map((i) => [i.id, `${i.name} · ${scopeName(i, data)}`]),
              ),
            }}
            onChange={(key) => {
              setCredential(key);
              setBinding(personal);
            }}
          />
          <div className="flex items-center justify-between gap-2">
            <p className={muted}>
              {provider === 'tencent'
                ? '使用 SecretId 与 SecretKey。'
                : provider === 'cloudflare'
                  ? '使用具备相应只读权限的 API 令牌。'
                  : '使用个人访问令牌。'}
            </p>
            <Button size="sm" variant="secondary" onClick={() => setCreating(true)}>
              新建凭证
            </Button>
          </div>
        </div>
        {selected?.projectId ? (
          <p>凭证限定范围为 {scopeName(selected, data)}</p>
        ) : (
          <TargetFields data={data} target={binding} change={setBinding} link />
        )}
        <p className={muted}>
          保存后可手动检测。检测会将凭证发送到所选服务商的官方接口，只查询身份或资源列表。
        </p>
        {error && (
          <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
            {error}
          </p>
        )}
      </form>
    </Modal>
  );
}
