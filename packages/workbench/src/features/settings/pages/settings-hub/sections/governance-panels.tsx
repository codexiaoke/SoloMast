import type { SecretSummary } from '@solomast/api-client';

import { KeyIcon, PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface SecretsPanelProps {
  userId: string | undefined;
  secrets: readonly SecretSummary[];
  loadingSecrets: boolean;
  deletingSecretId: string | null;
  onOpenCreateSecret: () => void;
  onDeleteSecret: (secretId: string, name: string) => void;
}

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

/** Clean write-only secret list showing name, masked hint, and scope without raw internal IDs. */
export function SecretsPanel({
  userId,
  secrets,
  loadingSecrets,
  deletingSecretId,
  onOpenCreateSecret,
  onDeleteSecret,
}: SecretsPanelProps) {
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-[12.5px] text-[var(--sm-text-muted)]">
          已保存的密钥仅保留脱敏提示，永不明文回显。
        </p>
        <Button variant="primary" size="sm" onClick={onOpenCreateSecret}>
          <PlusIcon size={13} />
          新建密钥
        </Button>
      </div>

      {loadingSecrets ? (
        <SurfaceCard>
          <ListRowsSkeleton rows={3} />
        </SurfaceCard>
      ) : secrets.length === 0 ? (
        <SurfaceCard className="py-10 text-center">
          <p className="text-[13.5px] font-medium text-[var(--sm-text)]">还没有存储任何密钥</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            录入 API Key 后，即可在「模型管理」中直接绑定使用。
          </p>
          <Button variant="primary" size="sm" onClick={onOpenCreateSecret} className="mt-3">
            <PlusIcon size={13} />
            录入第一条密钥
          </Button>
        </SurfaceCard>
      ) : (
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
              {secret.createdBy === userId && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={deletingSecretId === secret.id}
                  onClick={() => onDeleteSecret(secret.id, secret.name)}
                >
                  {deletingSecretId === secret.id ? '删除中…' : '删除'}
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
