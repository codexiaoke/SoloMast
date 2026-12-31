import {
  type AppInstance,
  changeAppStore,
  changeVaultEntry,
  getVault,
  revealVaultEntry,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { muted } from './store';

function useAppVault() {
  const client = useApiClient();
  const { workspace, user } = useWorkspace();
  return {
    client,
    path: { workspaceId: workspace.id },
    owner: user?.id,
    queryKey: [workspace.id, 'settings', 'vault'] as const,
  };
}

export function PickSecret({ label, fill }: { label: string; fill: (value: string) => void }) {
  const [show, setShow] = useState(false);
  const { client, path, owner, queryKey } = useAppVault();
  const inventory = useQuery({
    queryKey,
    enabled: show,
    gcTime: 0,
    retry: false,
    queryFn: ({ signal }) => getVault({ client, path, signal }),
  });
  const entries =
    inventory.data?.entries.filter(
      (e) =>
        e.ownerId === owner &&
        !e.disabled &&
        !e.trashed &&
        e.revealable &&
        e.canView &&
        !e.provider &&
        !e.projectId &&
        ['login', 'database', 'generic', 'token', 'api'].includes(e.kind) &&
        (!e.expires || e.expires >= new Date().toISOString().slice(0, 10)),
    ) ?? [];
  const copy = useMutation({
    gcTime: 0,
    retry: false,
    networkMode: 'always',
    mutationFn: async (id: string) => {
      const item = entries.find((e) => e.id === id);
      if (!item) throw new Error('Entry unavailable');
      const { fields } = await revealVaultEntry({
        client,
        path,
        body: { id, revision: item.revision },
      });
      const value = fields.password ?? fields.value ?? fields.token;
      if (!value || !/^[A-Za-z0-9_./@+-]{8,160}$/.test(value))
        throw new Error('Unsupported password');
      return value;
    },
    onSuccess: (value) => {
      fill(value);
      setShow(false);
      copy.reset();
    },
  });
  if (!show)
    return (
      <Button size="sm" variant="ghost" onClick={() => setShow(true)}>
        从保险库填入
      </Button>
    );
  return (
    <div className="space-y-1">
      {inventory.isFetching ? (
        <p className={muted}>正在读取条目…</p>
      ) : inventory.error || !inventory.data?.session.unlocked ? (
        <p className={muted}>请先在「设置 → 密钥管理」解锁保险库。</p>
      ) : !entries.length ? (
        <p className={muted}>没有可用的个人或工作空间凭证。</p>
      ) : (
        <>
          <PopoverSelect
            fullWidth
            ariaLabel={`为${label}选择凭证`}
            value=""
            options={[
              { id: '', label: copy.isPending ? '正在读取…' : '选择要复制的凭证' },
              ...entries.map((e) => ({ id: e.id, label: e.name, description: e.folder })),
            ]}
            onChange={(id) => {
              if (id && !copy.isPending) copy.mutate(id);
            }}
          />
          <p className={muted}>复制当前值，后续轮换不会修改运行中的实例。</p>
        </>
      )}
      {copy.error && (
        <p role="alert" className={muted}>
          读取失败或密码格式不适用，请检查长度和字符。
        </p>
      )}
      <Button size="sm" variant="ghost" disabled={copy.isPending} onClick={() => setShow(false)}>
        收起
      </Button>
    </div>
  );
}

export function SaveSecret({
  item,
  field,
  label,
}: {
  item: AppInstance;
  field: string;
  label: string;
}) {
  const { client, path, queryKey } = useAppVault();
  const qc = useQueryClient();
  const save = useMutation({
    gcTime: 0,
    retry: false,
    networkMode: 'always',
    mutationFn: async () => {
      const info = await getVault({ client, path });
      if (!info.session.unlocked) throw new Error('Locked');
      const result = await changeAppStore({
        client,
        path,
        body: { action: 'reveal', id: item.id, generation: item.generation, key: field },
      });
      if (!result.secret) throw new Error('Missing credential');
      return changeVaultEntry({
        client,
        path,
        body: {
          action: 'create',
          name: `${item.name} · ${label}`.slice(0, 80),
          kind: 'generic',
          scope: 'personal',
          folder: '应用商店',
          fields: { value: result.secret },
          revealable: true,
        },
      });
    },
    onSuccess: () => {
      // Unlocking the settings page should immediately include the new personal entry.
      void qc.invalidateQueries({ queryKey });
    },
  });
  return (
    <>
      <Button
        size="sm"
        variant="ghost"
        disabled={save.isPending || save.isSuccess}
        onClick={() => save.mutate()}
      >
        {save.isSuccess ? '已存入个人保险库' : save.isPending ? '正在保存…' : '存入个人保险库'}
      </Button>
      {save.error && (
        <p className={muted} role="alert">
          未保存，请检查保险库是否已解锁。
        </p>
      )}
    </>
  );
}
