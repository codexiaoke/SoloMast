import type { CreateSecretRequest, SecretKind, SecretScope } from '@solomast/api-client';
import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';

const createSecretSchema = z.object({
  name: z.string().trim().min(1, '请填写密钥名称').max(100),
  value: z.string().min(1, '请填写需要加密存储的密钥明文'),
  description: z.string().trim().max(300).optional(),
});

const SCOPE_OPTIONS: readonly { id: SecretScope; label: string; description: string }[] = [
  { id: 'personal', label: '个人私有', description: '仅自己可见与调用，同空间其他成员不可使用' },
  { id: 'workspace', label: '工作区共享', description: '允许本工作区授权成员在模型或任务中引用' },
];

const KIND_OPTIONS: readonly { id: SecretKind; label: string; description: string }[] = [
  {
    id: 'llm_api_key',
    label: 'LLM API Key',
    description: '用于 OpenAI / Anthropic / Gemini 等模型',
  },
  { id: 'generic', label: '通用机密', description: 'DNS、存储、Webhook 或其他受加密保护的凭证' },
];

export interface CreateSecretDialogProps {
  open: boolean;
  submitting: boolean;
  onClose: () => void;
  onSubmit: (body: CreateSecretRequest) => void;
}

/** Modal dialog for adding a write-only AES-256-GCM encrypted secret to the vault. */
export function CreateSecretDialog({
  open,
  submitting,
  onClose,
  onSubmit,
}: CreateSecretDialogProps) {
  const [name, setName] = useState('');
  const [scope, setScope] = useState<SecretScope>('personal');
  const [kind, setKind] = useState<SecretKind>('llm_api_key');
  const [value, setValue] = useState('');
  const [description, setDescription] = useState('');
  const [errors, setErrors] = useState<{ name?: string; value?: string }>({});

  const resetAndClose = () => {
    setErrors({});
    onClose();
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = createSecretSchema.safeParse({ name, value, description });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ name: flat.name?.[0], value: flat.value?.[0] });
      return;
    }

    onSubmit({
      name: parsed.data.name,
      scope,
      kind,
      value: parsed.data.value,
      description: parsed.data.description || undefined,
    });
    setName('');
    setValue('');
    setDescription('');
    setErrors({});
  };

  return (
    <Modal
      open={open}
      onClose={resetAndClose}
      title="新建加密密钥"
      subtitle="明文仅在提交时经后端 AES-256-GCM 信封加密落盘，保存后永不再回显"
      footer={
        <>
          <Button variant="secondary" onClick={resetAndClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="create-secret-form" disabled={submitting}>
            {submitting ? '正在加密保存…' : '加密保存'}
          </Button>
        </>
      }
    >
      <form id="create-secret-form" noValidate onSubmit={handleSubmit} className="space-y-4">
        <div className="space-y-1.5">
          <label
            htmlFor="secret-name"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            密钥名称
          </label>
          <input
            id="secret-name"
            type="text"
            value={name}
            onChange={(event) => {
              setName(event.target.value);
              if (errors.name) setErrors((prev) => ({ ...prev, name: undefined }));
            }}
            placeholder="例如：OpenAI 个人调研 Key"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.name ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.name}</p>
          ) : null}
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">可见范围</span>
            <PopoverSelect
              ariaLabel="选择密钥可见范围"
              value={scope}
              options={SCOPE_OPTIONS}
              onChange={(next) => setScope(next as SecretScope)}
              className="w-full"
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">凭证类型</span>
            <PopoverSelect
              ariaLabel="选择密钥类型"
              value={kind}
              options={KIND_OPTIONS}
              onChange={(next) => setKind(next as SecretKind)}
              className="w-full"
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="secret-value"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            密钥明文（仅写一次）
          </label>
          <input
            id="secret-value"
            type="password"
            autoComplete="off"
            value={value}
            onChange={(event) => {
              setValue(event.target.value);
              if (errors.value) setErrors((prev) => ({ ...prev, value: undefined }));
            }}
            placeholder="例如：sk-..."
            className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.value ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.value}</p>
          ) : null}
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="secret-desc"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            用途备注（可选）
          </label>
          <input
            id="secret-desc"
            type="text"
            value={description}
            onChange={(event) => setDescription(event.target.value)}
            placeholder="说明用于哪个模型供应商或环境"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
        </div>
      </form>
    </Modal>
  );
}
