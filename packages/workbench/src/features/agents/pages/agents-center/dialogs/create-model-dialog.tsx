import type {
  AiModelAccessMode,
  AiModelProvider,
  CreateAiModelRequest,
  SecretSummary,
} from '@solomast/api-client';
import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';

const createModelSchema = z.object({
  name: z.string().trim().min(1, '请填写模型显示名称').max(100),
  modelName: z.string().trim().min(1, '请填写上游模型标识，如 gpt-4.1-mini').max(120),
});

const PROVIDER_OPTIONS: readonly { id: AiModelProvider; label: string; description: string }[] = [
  { id: 'openai_compatible', label: 'OpenAI 兼容', description: 'OpenAI / DeepSeek / OpenRouter' },
  { id: 'anthropic', label: 'Anthropic', description: 'Claude Sonnet / Opus Messages API' },
  { id: 'gemini', label: 'Google Gemini', description: 'Gemini 2.5 Pro / Flash（Header 鉴权）' },
  { id: 'ollama', label: '本地 Ollama', description: '默认 127.0.0.1:11434 零 API 成本' },
];

const ACCESS_MODE_OPTIONS: readonly {
  id: AiModelAccessMode;
  label: string;
  description: string;
}[] = [
  { id: 'personal', label: '个人私有', description: '额度与密钥仅自己可见' },
  { id: 'team', label: '团队共享', description: '工作区授权成员共用通道' },
  { id: 'local', label: '本机 / 设备模型', description: '运行在宿主机或内网设备上的模型' },
];

export interface CreateModelDialogProps {
  open: boolean;
  submitting: boolean;
  secrets: readonly SecretSummary[];
  onClose: () => void;
  onSubmit: (body: CreateAiModelRequest) => void;
}

/** Modal dialog for registering a personal, team, or local AI model profile. */
export function CreateModelDialog({
  open,
  submitting,
  secrets,
  onClose,
  onSubmit,
}: CreateModelDialogProps) {
  const [name, setName] = useState('');
  const [provider, setProvider] = useState<AiModelProvider>('openai_compatible');
  const [modelName, setModelName] = useState('');
  const [baseUrl, setBaseUrl] = useState('');
  const [accessMode, setAccessMode] = useState<AiModelAccessMode>('personal');
  const [secretId, setSecretId] = useState<string>('');
  const [monthlyBudget, setMonthlyBudget] = useState('');
  const [errors, setErrors] = useState<{ name?: string; modelName?: string }>({});

  const secretOptions = [
    { id: '', label: '不绑定密钥（如本地 Ollama）', description: '无需认证头' },
    ...secrets.map((s) => ({
      id: s.id,
      label: `${s.name} (${s.hint})`,
      description: s.scope === 'personal' ? '个人私有' : '工作区共享',
    })),
  ];

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = createModelSchema.safeParse({ name, modelName });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ name: flat.name?.[0], modelName: flat.modelName?.[0] });
      return;
    }

    const parsedBudget = monthlyBudget.trim() ? Number(monthlyBudget.trim()) : null;
    onSubmit({
      name: parsed.data.name,
      provider,
      modelName: parsed.data.modelName,
      baseUrl: baseUrl.trim() || undefined,
      accessMode,
      secretId: secretId || null,
      monthlyBudgetUsd:
        parsedBudget !== null && Number.isFinite(parsedBudget) && parsedBudget >= 0
          ? parsedBudget
          : null,
    });
    setName('');
    setModelName('');
    setBaseUrl('');
    setMonthlyBudget('');
    setErrors({});
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="注册 AI 模型配置"
      subtitle="严格通过 secretId 引用加密密钥，支持独立月预算上限与手动切换策略"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="create-model-form" disabled={submitting}>
            {submitting ? '正在保存…' : '保存模型'}
          </Button>
        </>
      }
    >
      <form id="create-model-form" noValidate onSubmit={handleSubmit} className="space-y-3.5">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor="mdl-name"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              显示名称
            </label>
            <input
              id="mdl-name"
              type="text"
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="例如：个人 GPT-4.1 mini"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
            {errors.name ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.name}</p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <label htmlFor="mdl-id" className="block text-[12px] font-medium text-[var(--sm-text)]">
              上游模型 ID
            </label>
            <input
              id="mdl-id"
              type="text"
              value={modelName}
              onChange={(event) => setModelName(event.target.value)}
              placeholder="gpt-4.1-mini / qwen2.5:14b"
              className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
            {errors.modelName ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.modelName}</p>
            ) : null}
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">协议类型</span>
            <PopoverSelect
              ariaLabel="选择模型协议"
              value={provider}
              options={PROVIDER_OPTIONS}
              onChange={(next) => {
                const nextProvider = next as AiModelProvider;
                setProvider(nextProvider);
                if (nextProvider === 'ollama') setAccessMode('local');
              }}
              className="w-full"
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">
              归属与可见性
            </span>
            <PopoverSelect
              ariaLabel="选择模型可见模式"
              value={accessMode}
              options={ACCESS_MODE_OPTIONS}
              onChange={(next) => setAccessMode(next as AiModelAccessMode)}
              className="w-full"
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <span className="block text-[12px] font-medium text-[var(--sm-text)]">
            绑定密钥库凭证（可选）
          </span>
          <PopoverSelect
            ariaLabel="选择绑定密钥"
            value={secretId}
            options={secretOptions}
            onChange={setSecretId}
            className="w-full"
          />
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor="mdl-url"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              自定义 Base URL（可选）
            </label>
            <input
              id="mdl-url"
              type="url"
              value={baseUrl}
              onChange={(event) => setBaseUrl(event.target.value)}
              placeholder={
                provider === 'ollama' ? 'http://127.0.0.1:11434' : '留空使用官方默认地址'
              }
              className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="mdl-budget"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              月预算上限 USD（可选）
            </label>
            <input
              id="mdl-budget"
              type="number"
              min="0"
              step="0.5"
              value={monthlyBudget}
              onChange={(event) => setMonthlyBudget(event.target.value)}
              placeholder="例如：20"
              className="sm-mono w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
