import type { SecretSummary } from '@solomast/api-client';

import { KeyIcon, PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface SecretsPanelProps {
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
  generic: '通用机密',
};

/** Real write-only secret vault prohibiting plaintext display in client UI. */
export function SecretsPanel({
  secrets,
  loadingSecrets,
  deletingSecretId,
  onOpenCreateSecret,
  onDeleteSecret,
}: SecretsPanelProps) {
  return (
    <SurfaceCard className="space-y-3.5">
      <SectionHeader
        title="密钥管理中心（仅展示加密引用，永不明文回显）"
        subtitle="模型、任务与操作日志仅保存安全引用，提交后永不明文回显"
        badge={<Badge tone="ok">加密存储</Badge>}
        action={
          <Button variant="primary" size="sm" onClick={onOpenCreateSecret}>
            <PlusIcon size={13} />
            新建密钥
          </Button>
        }
      />

      {loadingSecrets ? (
        <ListRowsSkeleton rows={3} />
      ) : secrets.length === 0 ? (
        <div className="rounded-[var(--sm-radius-md)] border border-dashed border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-4 py-8 text-center">
          <p className="text-[13px] font-medium text-[var(--sm-text)]">当前工作区尚无已存储密钥</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            先录入一条 LLM API Key（如 OpenAI / Anthropic / Gemini），即可在「模型管理」中绑定使用。
          </p>
          <Button variant="primary" size="sm" onClick={onOpenCreateSecret} className="mt-3">
            <PlusIcon size={13} />
            录入第一条密钥
          </Button>
        </div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)]">
          {secrets.map((secret) => (
            <div key={secret.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <KeyIcon size={13} className="text-[var(--sm-tint-indigo-fg)]" />
                  <span className="text-[13px] font-semibold text-[var(--sm-text)]">
                    {secret.name}
                  </span>
                  <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                    {secret.hint}
                  </span>
                  <PropPill mono>{secret.id}</PropPill>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge tone={secret.scope === 'personal' ? 'accent' : 'ok'}>
                    {SCOPE_LABELS[secret.scope]}
                  </Badge>
                  <PropPill>{KIND_LABELS[secret.kind]}</PropPill>
                  {secret.description ? (
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      {secret.description}
                    </span>
                  ) : null}
                </div>
              </div>
              <Button
                variant="danger-outline"
                size="sm"
                disabled={deletingSecretId === secret.id}
                onClick={() => onDeleteSecret(secret.id, secret.name)}
              >
                {deletingSecretId === secret.id ? '删除中…' : '删除'}
              </Button>
            </div>
          ))}
        </div>
      )}
    </SurfaceCard>
  );
}
