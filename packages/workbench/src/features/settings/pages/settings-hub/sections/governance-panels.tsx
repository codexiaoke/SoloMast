import type { SecretSummary } from '@solomast/api-client';
import { useState } from 'react';
import { useWorkspace } from '../../../../../core/workspace-context';
import { KeyIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useCreateSecret, useDeleteSecret, useSecretsList } from '../../../api/use-settings';
import { CreateSecretDialog } from '../dialogs/create-secret-dialog';
import type { Vault } from '../use-vault';

const SCOPE_LABELS: Record<SecretSummary['scope'], string> = {
  personal: '个人私有',
  workspace: '工作区共享',
  project: '项目范围',
  environment: '环境范围',
};

const KIND_LABELS: Record<SecretSummary['kind'], string> = {
  llm_api_key: 'LLM API Key',
  generic: '通用凭据',
};

export function MachineKeys({
  vault,
  create,
  close,
}: {
  vault: Vault;
  create: boolean;
  close: () => void;
}) {
  const { workspace } = useWorkspace();
  const [deleting, setDeleting] = useState('');
  const list = useSecretsList(workspace.id);
  const add = useCreateSecret(workspace.id);
  const remove = useDeleteSecret(workspace.id);
  const secrets = list.data ?? [];
  const deletingSecretId = remove.isPending ? deleting : null;
  return (
    <div className="min-w-0 space-y-3 overflow-y-auto p-5 sm:p-6">
      {list.isError ? (
        <Button variant="secondary" onClick={() => void list.refetch()}>
          重新加载密钥
        </Button>
      ) : list.isLoading ? (
        <SurfaceCard>
          <ListRowsSkeleton rows={3} />
        </SurfaceCard>
      ) : secrets.length === 0 ? (
        <SurfaceCard className="py-10 text-center">
          <p className="text-[13.5px] font-medium text-[var(--sm-text)]">还没有模型或 Git 密钥</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            密钥保存后仅能引用，无法查看原值。
          </p>
        </SurfaceCard>
      ) : (
        <>
          <p className="text-[12.5px] text-[var(--sm-text-muted)]">
            密钥保存后仅能引用，无法查看原值。
          </p>
          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
            {secrets.map((secret) => (
              <div
                key={secret.id}
                className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <KeyIcon size={14} className="shrink-0 text-[var(--sm-text-muted)]" />
                    <span className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                      {secret.name}
                    </span>
                    <span className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                      {secret.hint}
                    </span>
                  </div>
                  <p className="pl-[24px] text-[12px] text-[var(--sm-text-muted)]">
                    {SCOPE_LABELS[secret.scope]} · {KIND_LABELS[secret.kind]}
                    {secret.description ? ` · ${secret.description}` : ''}
                  </p>
                </div>
                {secret.createdBy === vault.userId && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={deletingSecretId === secret.id}
                    onClick={() => setDeleting(secret.id)}
                  >
                    {deletingSecretId === secret.id ? '删除中…' : '删除'}
                  </Button>
                )}
              </div>
            ))}
          </div>
        </>
      )}
      {create && (
        <CreateSecretDialog
          open
          submitting={add.isPending}
          onClose={close}
          onSubmit={(body) =>
            add.mutate(body, {
              onSuccess: close,
              onError: vault.report,
              onSettled: () => add.reset(),
            })
          }
        />
      )}
      {deleting && (
        <Modal
          open
          title="删除密钥"
          onClose={() => setDeleting('')}
          footer={
            <>
              <Button variant="secondary" onClick={() => setDeleting('')}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                onClick={() =>
                  remove.mutate(deleting, {
                    onSuccess: () => setDeleting(''),
                    onError: vault.report,
                  })
                }
              >
                确认删除
              </Button>
            </>
          }
        >
          删除「{list.data?.find((i) => i.id === deleting)?.name}」后无法恢复，使用该密钥的 Git
          任务可能中断。
        </Modal>
      )}
    </div>
  );
}
