import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../../../shared/components/ui/button';
import { Drawer } from '../../../../../shared/components/ui/dialog-shells';
import { muted } from '../apps/store';
import { algorithms, downloadPEM, managedLabel } from './certificate-model';
import { useDNSLinks } from './dns-dialog';
import { grid, Input, line, Pick, Toggle, warn } from './fields';
import { type Item, problem, type Spec, toOptions, useChange } from './hosting';

export function accountSpec(authority: boolean): Spec {
  return authority
    ? { kind: 'authority', name: '', algorithm: 'ec256' }
    : { kind: 'acmeAccount', provider: 'letsencrypt', name: '', algorithm: 'ec256' };
}
export function AccountFields({ v, set }: { v: Spec; set: (v: Spec) => void }) {
  const ca = v.kind === 'authority';
  return (
    <div className={grid}>
      {ca ? (
        <Input
          label="CA 名称"
          value={v.name}
          placeholder="例如 内部服务 CA"
          set={(name) => set({ ...v, name })}
        />
      ) : (
        <Input
          label="ACME 账户邮箱"
          value={v.acmeEmail}
          placeholder="admin@example.com"
          set={(email) =>
            set({
              ...v,
              acmeEmail: email.trim().toLowerCase(),
              name: email.trim().toLowerCase(),
              acmeTerms: false,
            })
          }
        />
      )}
      <Pick
        label={ca ? 'CA 密钥算法' : '账户密钥算法'}
        value={v.algorithm}
        options={toOptions(algorithms)}
        set={(algorithm) => set({ ...v, algorithm })}
      />
      {ca ? (
        <p className={`${muted} sm:col-span-2`}>
          根证书有效期 10 年。将根证书安装到需要信任它的设备上。
        </p>
      ) : (
        <div className="sm:col-span-2">
          <Toggle
            label="我同意 Let’s Encrypt 服务条款"
            value={v.acmeTerms}
            set={(acmeTerms) => set({ ...v, acmeTerms })}
          />
          <a
            className="ml-3 text-xs underline"
            href="https://letsencrypt.org/repository/"
            target="_blank"
            rel="noreferrer"
          >
            查看条款
          </a>
          <p className={muted}>首次申请时注册账户，后续申请可复用。</p>
        </div>
      )}
    </div>
  );
}
export function accountError(v: Spec) {
  if (!v.name.trim()) return v.kind === 'authority' ? '请填写 CA 名称。' : '请填写账户邮箱。';
  if (v.kind === 'authority') return '';
  if (!/^\S+@[^@\s]+\.[^@\s]+$/.test(v.name)) return '请填写有效邮箱。';
  return v.acmeTerms ? '' : '申请前需同意 Let’s Encrypt 服务条款。';
}

export function AccountList({
  items,
  ca = false,
  close,
}: {
  items: Item[];
  ca?: boolean;
  close: () => void;
}) {
  const [v, set] = useState(() => accountSpec(ca));
  const [remove, confirm] = useState('');
  const [error, fail] = useState('');
  const change = useChange();
  const rows = items.filter((r) => r.spec.kind === v.kind);
  const title = ca ? '本地 CA' : 'ACME 账户';
  const [creating, create] = useState(ca);
  const managed = items.filter(
    (r) => r.spec.kind === 'certificate' && r.spec.type === 'acme' && !r.spec.accountId,
  );
  return (
    <Drawer
      open
      title={ca ? title : '高级设置'}
      subtitle={ca ? '签发内部网站证书' : 'ACME 账户 · Let’s Encrypt'}
      onClose={() => {
        if (!change.isPending) close();
      }}
    >
      <div className="space-y-5 text-[13px]">
        <div className="divide-y divide-[var(--sm-hairline)]">
          {!ca && (
            <div className="space-y-1 pb-4">
              <div className="flex items-center justify-between gap-2">
                <h3 className="font-semibold">{managedLabel}</h3>
                <span className={muted}>默认账户</span>
              </div>
              <p className={muted}>
                首次申请时自动创建，当前工作空间的证书可共用此账户。无需填写邮箱。
              </p>
              {!!managed.length && (
                <p className={`${muted} break-all`}>
                  关联 {managed.map((r) => r.spec.name).join('、')}
                </p>
              )}
            </div>
          )}
          {ca && rows.length === 0 && <p className={muted}>暂无{title}</p>}
          {rows.map((r) => {
            const used = items.filter(
              (i) => i.spec.accountId === r.id || i.spec.authorityId === r.id,
            );
            return (
              <div key={r.id} className="flex flex-wrap items-center gap-2 py-3">
                <div className="min-w-0 flex-1 break-all">
                  <p className="font-medium">{r.spec.name}</p>
                  <p className={muted}>
                    {r.spec.expires ? `${r.spec.expires} 到期 · ` : ''}
                    {used.length
                      ? `关联 ${used.map((i) => i.spec.name).join('、')}`
                      : '暂无关联证书'}
                  </p>
                </div>
                {ca && (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={change.isPending}
                    onClick={() =>
                      change.mutate(
                        { action: 'detail', id: r.id, revision: r.revision },
                        {
                          onSuccess: (res) => {
                            const pem = res.history[0]?.spec.pem;
                            if (pem) downloadPEM(`root-${r.id}`, pem);
                          },
                        },
                      )
                    }
                  >
                    下载根证书
                  </Button>
                )}
                {remove === r.id && (
                  <Button size="sm" variant="ghost" onClick={() => confirm('')}>
                    取消
                  </Button>
                )}
                <Button
                  size="sm"
                  variant={remove === r.id ? 'danger-outline' : 'ghost'}
                  disabled={!!used.length || change.isPending}
                  onClick={() =>
                    remove === r.id
                      ? change.mutate({ action: 'remove', id: r.id, revision: r.revision })
                      : confirm(r.id)
                  }
                >
                  {remove === r.id ? '确认删除' : '删除'}
                </Button>
              </div>
            );
          })}
        </div>
        {!creating ? (
          <>
            <Button variant="secondary" onClick={() => create(true)}>
              新建自定义账户
            </Button>
            {change.error && <p className={warn}>{problem(change.error)}</p>}
          </>
        ) : (
          <section className={`${line} space-y-4`}>
            <h3 className="font-semibold">新建{title}</h3>
            <AccountFields
              v={v}
              set={(next) => {
                set(next);
                fail('');
              }}
            />
            {(error || change.error) && (
              <p role="alert" className={warn}>
                {error || problem(change.error)}
              </p>
            )}
            <Button
              disabled={change.isPending}
              onClick={() => {
                const issue = accountError(v);
                if (issue) return fail(issue);
                change.mutate(
                  { action: 'save', spec: v },
                  {
                    onSuccess: () => {
                      set(accountSpec(ca));
                      create(ca);
                    },
                  },
                );
              }}
            >
              创建{title}
            </Button>
          </section>
        )}
      </div>
    </Drawer>
  );
}

export function DNSAccounts({ close }: { close: () => void }) {
  const { links, active } = useDNSLinks();
  const navigate = useNavigate();
  return (
    <Drawer
      open
      title="DNS 账户"
      onClose={close}
      footer={
        <Button
          onClick={() =>
            void navigate({
              to: '/settings',
              search: { tab: links.error ? 'secrets' : 'connections' },
            })
          }
        >
          {links.error ? '前往密钥管理' : '管理服务连接'}
        </Button>
      }
    >
      <p className={muted}>
        自动验证使用工作空间中已通过检查的 Cloudflare 或腾讯云 DNSPod 连接，账户需有编辑 DNS
        记录的权限。
      </p>
      {links.error ? (
        <p className={warn}>{problem(links.error)}</p>
      ) : links.isPending ? (
        <p className={muted}>正在读取…</p>
      ) : !active.length ? (
        <p>暂无可用的 DNS 账户</p>
      ) : (
        active.map((l) => (
          <div key={l.id} className={`${line} flex items-center justify-between text-[13px]`}>
            <strong>{l.name}</strong>
            <span className={muted}>
              {l.provider === 'tencent' ? '腾讯云 DNSPod' : 'Cloudflare'} · 已验证
            </span>
          </div>
        ))
      )}
    </Drawer>
  );
}
