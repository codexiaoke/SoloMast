import {
  changeServiceLink,
  changeVaultEntry,
  getVault,
  isApiClientError,
  listServiceLinks,
  revealVaultEntry,
  type ServiceLinkChange,
  updateVaultSession,
  type VaultChange,
  type VaultInventory,
  type VaultItem,
  type VaultSessionChange,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';

const errors: Record<string, string> = {
  SECRET_IN_USE: '模型正在使用这条密钥，请先解除绑定。',
  SECRET_NAME_CONFLICT: '此范围已存在同名密钥。',
  VAULT_PASSWORD: '密码不正确，请重新输入。',
  VAULT_REUSE: '保险库密码需与登录密码不同。',
  VAULT_WAIT: '尝试次数过多，请稍后再试。',
  VAULT_CONFLICT: '数据已更新，请刷新后重试。',
  VAULT_INVALID: '请检查必填字段、凭证类型和网址。',
  VAULT_HTTPS: '请通过 HTTPS 或本机地址打开保险库。',
  VAULT_LOCKED: '保险库已锁定，请重新解锁。',
  VAULT_DENIED: '你没有该条目的操作权限。',
  VAULT_TARGET: '项目或环境已变更，请重新选择。',
  VAULT_NOT_CONFIGURED: '请先为面板配置持久化主密钥，再使用保险库。',
  VAULT_IN_USE: '有连接正在使用，请先更换凭证或移除连接。',
  VAULT_ROTATION_FAILED: '新凭证未通过关联服务检测，仍使用原凭证。',
  CONNECTION_NAME: '该连接名称已存在，请换一个名称。',
  CONNECTION_SCOPE: '凭证已停用、过期或不适用于这个范围。',
  CONNECTION_INVALID: '请核对凭证、服务类型和目标账号。',
};
export function vaultError(e: unknown) {
  return isApiClientError(e)
    ? (errors[e.code] ?? '请求未完成，请检查连接与权限。')
    : '操作未完成，请稍后重试。';
}

export function useVault(showLinks: boolean) {
  const client = useApiClient();
  const { workspace, user } = useWorkspace();
  const qc = useQueryClient();
  const toast = useToastStore((s) => s.show);
  const workspaceId = workspace.id;
  const path = { workspaceId };
  const queryKey = [workspaceId, 'settings', 'vault'] as const;
  const inventory = useQuery({
    queryKey,
    queryFn: ({ signal }) => getVault({ client, path, signal }),
    gcTime: 0,
    retry: false,
    staleTime: 0,
    refetchOnWindowFocus: true,
    refetchInterval: (q) => (q.state.data?.session.unlocked ? 30000 : false),
  });
  const [sealed, setSealed] = useState(false);
  const unlocked = !!inventory.data?.session.unlocked && !sealed && !inventory.error;
  const links = useQuery({
    queryKey: [...queryKey, 'connections'],
    queryFn: ({ signal }) => listServiceLinks({ client, path, signal }),
    enabled: unlocked && showLinks,
    refetchInterval: 30000,
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: true,
  });
  // Keep plaintext inputs and reveal results out of mutation keys, variables and cached responses.
  const work = useRef<null | (() => Promise<void>)>(null);
  const mutation = useMutation({
    gcTime: 0,
    networkMode: 'always',
    mutationFn: async () => {
      await work.current?.();
    },
  });
  async function run(job: () => Promise<void>) {
    if (work.current) return;
    work.current = job;
    try {
      await mutation.mutateAsync();
    } catch (e) {
      if (isApiClientError(e) && e.code === 'VAULT_LOCKED') {
        setSealed(true);
        void inventory.refetch();
      }
      throw e;
    } finally {
      work.current = null;
    }
  }
  async function refresh() {
    await qc.invalidateQueries({ queryKey });
  }
  async function session(body: VaultSessionChange) {
    await run(async () => {
      await updateVaultSession({ client, path, body });
      await inventory.refetch();
      setSealed(false);
    });
  }
  const channel = useRef<BroadcastChannel | null>(null);
  // Seal sibling tabs without exchanging secrets or broadcasting unlock authority.
  useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return;
    const bus = new BroadcastChannel(`solomast-vault-${workspaceId}-${user?.id}`);
    channel.current = bus;
    bus.onmessage = (event) => {
      if (event.data === 'lock') {
        setSealed(true);
        qc.removeQueries({ queryKey: [workspaceId, 'settings', 'vault'] });
      }
    };
    return () => {
      channel.current = null;
      bus.close();
    };
  }, [workspaceId, user?.id, qc]);
  async function lock() {
    channel.current?.postMessage('lock');
    setSealed(true);
    await qc.cancelQueries({ queryKey });
    qc.removeQueries({ queryKey: [...queryKey, 'connections'] });
    qc.setQueryData<VaultInventory>(queryKey, {
      session: { configured: true, unlocked: false },
      entries: [],
      members: [],
      targets: [],
    });
    try {
      await updateVaultSession({ client, path, body: { action: 'lock' } });
    } catch {
      toast('已隐藏本页，未能确认服务端锁定。');
    }
  }
  const lockRef = useRef(lock);
  lockRef.current = lock;
  const expires = inventory.data?.session.expires;
  // The API enforces the deadline too. Passive polling never extends the session.
  useEffect(() => {
    if (!unlocked || !expires) return;
    let cancelled = false;
    const deadline = Date.parse(expires);
    const ms = Math.max(0, Math.min(300000, deadline - Date.now()));
    const timer = setTimeout(() => {
      // A second active tab may have extended this login's deadline.
      setSealed(true);
      void qc.invalidateQueries({ queryKey: [workspaceId, 'settings', 'vault'] }).then(() => {
        if (
          qc.getQueryData<VaultInventory>([workspaceId, 'settings', 'vault'])?.session.expires !==
          expires
        )
          setSealed(false);
      });
    }, ms);
    let pending = false;
    const touch = () => {
      if (pending || deadline - Date.now() > 240000 || Date.now() >= deadline) return;
      pending = true;
      void updateVaultSession({ client, path: { workspaceId }, body: { action: 'touch' } })
        .then((next) => {
          if (!cancelled)
            qc.setQueryData<VaultInventory>([workspaceId, 'settings', 'vault'], (v) =>
              v?.session.unlocked ? { ...v, session: next } : v,
            );
        })
        .catch(() => {
          if (!cancelled) void lockRef.current();
        });
    };
    window.addEventListener('keydown', touch);
    window.addEventListener('pointerdown', touch);
    return () => {
      cancelled = true;
      clearTimeout(timer);
      window.removeEventListener('keydown', touch);
      window.removeEventListener('pointerdown', touch);
    };
  }, [expires, unlocked, workspaceId, client, qc]);
  function change(body: VaultChange, done?: (id: string) => void) {
    return run(async () => {
      const result = await changeVaultEntry({ client, path, body });
      await refresh();
      done?.(result.id);
    });
  }
  function reveal(item: VaultItem, done: (fields: Record<string, string>) => void) {
    return run(async () => {
      const r = await revealVaultEntry({
        client,
        path,
        body: { id: item.id, revision: item.revision },
      });
      done(r.fields);
      void inventory.refetch();
    });
  }
  function link(body: ServiceLinkChange, done?: (id: string) => void) {
    return run(async () => {
      const result = await changeServiceLink({ client, path, body });
      await refresh();
      done?.(result.id);
    });
  }
  return {
    inventory,
    links,
    unlocked,
    busy: mutation.isPending,
    userId: user?.id,
    change,
    session,
    lock,
    reveal,
    link,
    toast,
    report: (e: unknown) => toast(vaultError(e)),
  };
}
export type Vault = ReturnType<typeof useVault>;
