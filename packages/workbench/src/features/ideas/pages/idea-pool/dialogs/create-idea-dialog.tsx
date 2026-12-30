import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import type { CreateIdeaInput } from '../../../api/use-ideas';

const createIdeaSchema = z.object({
  title: z.string().trim().min(4, '请用至少 4 个字概括你的想法'),
  summary: z.string().trim().min(8, '请补充至少 8 个字的背景或思路'),
});

const CATEGORY_OPTIONS = [
  { id: '开发工具', label: '开发工具', description: 'CLI、IDE 扩展与工程效率工具' },
  { id: 'SaaS 组件', label: 'SaaS 组件', description: '独立站插件、计费与反馈能力' },
  { id: '运维工具', label: '运维工具', description: '数据库巡检、监控与自动化部署' },
  { id: '效率工具', label: '效率工具', description: '个人知识流、跨端协同小工具' },
] as const;

export interface CreateIdeaDialogProps {
  open: boolean;
  onClose: () => void;
  onSubmit: (input: CreateIdeaInput) => void;
}

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]';

/** Modal dialog for quickly recording an idea: headline and context first, metadata cleanly grouped below. */
export function CreateIdeaDialog({ open, onClose, onSubmit }: CreateIdeaDialogProps) {
  const [title, setTitle] = useState('');
  const [category, setCategory] = useState<string>('开发工具');
  const [tagsRaw, setTagsRaw] = useState('');
  const [summary, setSummary] = useState('');
  const [errors, setErrors] = useState<{ title?: string; summary?: string }>({});

  const resetAndClose = () => {
    setErrors({});
    onClose();
  };

  const handleFormSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = createIdeaSchema.safeParse({ title, summary });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ title: flat.title?.[0], summary: flat.summary?.[0] });
      return;
    }

    const tags = tagsRaw
      .split(/[,，\s]+/)
      .map((item) => item.trim())
      .filter(Boolean);

    onSubmit({
      title: parsed.data.title,
      category,
      tags,
      summary: parsed.data.summary,
    });
    setTitle('');
    setTagsRaw('');
    setSummary('');
    setErrors({});
  };

  return (
    <Modal
      open={open}
      onClose={resetAndClose}
      title="记录新想法"
      subtitle="先随手记下灵感，保存后不会自动触发调研或消耗额度"
      footer={
        <>
          <Button variant="secondary" onClick={resetAndClose}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="create-idea-form">
            保存想法
          </Button>
        </>
      }
    >
      <form id="create-idea-form" noValidate onSubmit={handleFormSubmit} className="space-y-5">
        <div className="space-y-4">
          <div className="space-y-1.5">
            <label
              htmlFor="idea-title"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              想法标题
            </label>
            <input
              id="idea-title"
              type="text"
              value={title}
              onChange={(event) => {
                setTitle(event.target.value);
                if (errors.title) setErrors((prev) => ({ ...prev, title: undefined }));
              }}
              placeholder="一句话概括想做的产品或功能"
              className={INPUT_CLASS}
            />
            {errors.title ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.title}</p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="idea-summary"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              背景痛点与初步思路
            </label>
            <textarea
              id="idea-summary"
              rows={4}
              value={summary}
              onChange={(event) => {
                setSummary(event.target.value);
                if (errors.summary) setErrors((prev) => ({ ...prev, summary: undefined }));
              }}
              placeholder="想解决什么问题、目标用户是谁、为什么值得做…"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-[13px] leading-[1.6] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
            />
            {errors.summary ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.summary}</p>
            ) : null}
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3.5 border-t border-[var(--sm-hairline)] pt-4 sm:grid-cols-[172px_minmax(0,1fr)]">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">所属分类</span>
            <PopoverSelect
              ariaLabel="选择想法分类"
              value={category}
              options={CATEGORY_OPTIONS}
              onChange={setCategory}
              fullWidth
            />
          </div>

          <div className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-2">
              <label
                htmlFor="idea-tags"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                标签
              </label>
              <span className="text-[11px] text-[var(--sm-text-muted)]">可选，逗号分隔</span>
            </div>
            <input
              id="idea-tags"
              type="text"
              value={tagsRaw}
              onChange={(event) => setTagsRaw(event.target.value)}
              placeholder="例如：CLI, 独立开发"
              className={INPUT_CLASS}
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
