import { type AppInstance, changeAppStore, changeVaultEntry, getVault } from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Button } from '../../../../../shared/components/ui/button';
import { muted } from './store';

export function SaveSecret({
  item,
  field,
  label,
}: {
  item: AppInstance;
  field: string;
  label: string;
}) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const path = { workspaceId: workspace.id };
  const queryKey = [workspace.id, 'settings', 'vault'] as const;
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
