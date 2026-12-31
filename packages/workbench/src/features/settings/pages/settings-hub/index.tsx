import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import {
  KeyIcon,
  LockIcon,
  PlusIcon,
  SlidersIcon,
} from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { Modal } from '../../../../shared/components/ui/dialog-shells';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { ListRowsSkeleton } from '../../../../shared/components/ui/skeleton';
import { PasswordForm } from './dialogs/password-form';
import { ConnectionPanel } from './sections/connection-panel';
import { VaultPanel } from './sections/vault-panel';
import { useVault, vaultError } from './use-vault';

export type SettingsTab = 'connections' | 'secrets' | 'configs';
export interface SettingsHubPageProps {
  initialTab?: SettingsTab;
}

export function SettingsHubPage({ initialTab = 'secrets' }: SettingsHubPageProps) {
  const { workspace, user } = useWorkspace();
  const navigate = useNavigate();
  if (initialTab === 'configs')
    return (
      <PageShell title="配置中心">
        <NotConnectedState
          title="配置中心暂未接入"
          description="全局默认、设备级与项目级分层配置管理尚未接入后端。"
          actionLabel="前往密钥管理"
          onAction={() => void navigate({ to: '/settings', search: { tab: 'secrets' } })}
        />
      </PageShell>
    );
  return (
    <Hub
      key={[workspace.id, user?.id, initialTab].join('/')}
      connections={initialTab === 'connections'}
    />
  );
}

function Hub({ connections }: { connections: boolean }) {
  const vault = useVault(connections);
  const [changing, setChanging] = useState(false);
  const [adding, setAdding] = useState(false);
  const { unlocked, inventory: q } = vault;
  const data = q.data;
  // A newly unlocked session must never reopen a previous draft.
  useEffect(() => {
    if (!unlocked) {
      setChanging(false);
      setAdding(false);
    }
  }, [unlocked]);
  const security = (
    <>
      <Button
        variant="ghost"
        className="@max-[560px]:size-8 @max-[560px]:px-0"
        title="修改保险库密码"
        aria-label="修改保险库密码"
        onClick={() => setChanging(true)}
      >
        <SlidersIcon size={14} className="sm:hidden @max-[560px]:block" />
        <span className="hidden sm:inline @max-[560px]:hidden">修改保险库密码</span>
      </Button>
      <Button
        variant="secondary"
        title="锁定"
        aria-label="锁定"
        className="@max-[560px]:size-8 @max-[560px]:px-0"
        onClick={() => void vault.lock()}
      >
        <LockIcon size={14} />
        <span className="@max-[560px]:hidden">锁定</span>
      </Button>
      {changing && (
        <Modal
          open
          title="修改保险库密码"
          subtitle="保存后其他登录会话需要重新解锁。"
          onClose={() => setChanging(false)}
        >
          <PasswordForm vault={vault} mode="change" done={() => setChanging(false)} />
        </Modal>
      )}
    </>
  );
  if (unlocked && data && !connections) {
    return <VaultPanel vault={vault} data={data} security={security} />;
  }
  return (
    <PageShell
      title={connections ? '服务连接' : '密钥管理'}
      actions={
        unlocked && (
          <>
            {security}
            <Button onClick={() => setAdding(true)}>
              <PlusIcon size={14} />
              添加连接
            </Button>
          </>
        )
      }
    >
      {q.isError ? (
        <div className="py-16 text-center text-sm">
          {vaultError(q.error)}{' '}
          <Button variant="secondary" onClick={() => void q.refetch()}>
            重试
          </Button>
        </div>
      ) : !data ? (
        <ListRowsSkeleton />
      ) : !unlocked ? (
        <section className="mx-auto my-[7vh] w-full max-w-[398px] rounded-2xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-7 shadow-[var(--sm-stage-shadow)]">
          <span className="mb-5 inline-flex rounded-xl bg-[var(--sm-tint-indigo-bg)] p-3 text-[var(--sm-tint-indigo-fg)]">
            <KeyIcon size={22} />
          </span>
          <h2 className="mb-2 text-[18px] font-semibold">
            {data.session.configured ? '解锁保险库' : '设置保险库密码'}
          </h2>
          <p className="mb-6 text-[13px] leading-5 text-[var(--sm-text-muted)]">
            {data.session.configured
              ? '解锁后可管理密码和服务连接。空闲 5 分钟后自动锁定。'
              : '为当前空间设置独立密码。请妥善保管，忘记后无法通过登录密码重置。'}
          </p>
          <PasswordForm vault={vault} mode={data.session.configured ? 'unlock' : 'setup'} />
        </section>
      ) : (
        <ConnectionPanel vault={vault} data={data} adding={adding} close={() => setAdding(false)} />
      )}
    </PageShell>
  );
}
