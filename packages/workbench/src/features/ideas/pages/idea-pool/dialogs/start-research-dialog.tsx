import type { AiModel, ResearchMode } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import type { IdeaViewItem, StartResearchFormInput } from '../../../api/use-ideas';

const MODE_OPTIONS: readonly { id: ResearchMode; label: string; description: string }[] = [
  { id: 'focused', label: '专项调研', description: '针对具体问题快速检索验证并给出引用来源' },
  {
    id: 'comprehensive',
    label: '全面可行性调研',
    description: '覆盖市场痛点、竞品、技术方案与待确认边界',
  },
];

export interface StartResearchDialogProps {
  open: boolean;
  idea: IdeaViewItem | undefined;
  models: readonly AiModel[];
  submitting: boolean;
  onClose: () => void;
  onOpenModelsPage: () => void;
  onSubmit: (input: StartResearchFormInput) => void;
}

/** Modal dialog requiring explicit manual model selection before launching background research. */
export function StartResearchDialog({
  open,
  idea,
  models,
  submitting,
  onClose,
  onOpenModelsPage,
  onSubmit,
}: StartResearchDialogProps) {
  const [modelId, setModelId] = useState('');
  const [mode, setMode] = useState<ResearchMode>('comprehensive');
  const [question, setQuestion] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open || !idea) return;
    setModelId((prev) => prev || models[0]?.id || '');
    setQuestion(
      `请调研「${idea.title}」的竞品格局、核心技术可行性与关键风险，并给出可验证的公网来源链接。`,
    );
    setError('');
  }, [idea, models, open]);

  const effectiveModelId = modelId || models[0]?.id || '';

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!idea) return;
    if (!effectiveModelId) {
      setError('请先在模型管理中注册并启用至少一个 AI 模型。');
      return;
    }
    const cleaned = question.trim();
    if (!cleaned) {
      setError('请填写需要调研的具体问题。');
      return;
    }
    setError('');
    onSubmit({
      ideaId: idea.id,
      modelId: effectiveModelId,
      mode,
      topic: idea.title.slice(0, 120),
      question: cleaned,
    });
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="发起后台云端调研"
      subtitle="任务将在云端后台持续执行，关闭页面不中断；绝不私自切换其他付费模型"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={submitting}>
            取消
          </Button>
          <Button
            variant="primary"
            type="submit"
            form="start-research-form"
            disabled={submitting || !effectiveModelId}
          >
            {submitting ? '正在入队…' : '加入后台调研队列'}
          </Button>
        </>
      }
    >
      <form id="start-research-form" noValidate onSubmit={handleSubmit} className="space-y-4">
        {models.length === 0 ? (
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] p-3 text-[12px] text-[var(--sm-tint-amber-fg)]">
            <p className="font-medium">当前工作区尚无已启用的 AI 模型</p>
            <p className="mt-1">
              SoloMast 不会默认隐式调用任何外部模型。请先前往「模型管理」配置 OpenAI
              兼容、Anthropic、Gemini 或本地 Ollama。
            </p>
            <Button variant="secondary" size="sm" onClick={onOpenModelsPage} className="mt-2.5">
              前往模型管理
            </Button>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
            <div className="space-y-1.5">
              <span className="block text-[12px] font-medium text-[var(--sm-text)]">
                指定执行模型
              </span>
              <PopoverSelect
                ariaLabel="选择后台调研模型"
                value={effectiveModelId}
                options={models.map((m) => ({
                  id: m.id,
                  label: m.name,
                  description: m.modelName,
                }))}
                onChange={setModelId}
                fullWidth
              />
            </div>

            <div className="space-y-1.5">
              <span className="block text-[12px] font-medium text-[var(--sm-text)]">调研深度</span>
              <PopoverSelect
                ariaLabel="选择调研模式"
                value={mode}
                options={MODE_OPTIONS}
                onChange={(next) => setMode(next as ResearchMode)}
                fullWidth
              />
            </div>
          </div>
        )}

        <div className="space-y-1.5">
          <label
            htmlFor="research-question"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            调研核心问题
          </label>
          <textarea
            id="research-question"
            rows={4}
            value={question}
            onChange={(event) => setQuestion(event.target.value)}
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-[13px] leading-[1.6] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
          />
        </div>

        {error ? <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{error}</p> : null}
      </form>
    </Modal>
  );
}
