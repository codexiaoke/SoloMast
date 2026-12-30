import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import type { CreateIdeaInput } from '../../../api/use-ideas';

const createIdeaSchema = z.object({
  title: z.string().trim().min(4, '请用至少 4 个字概括你的产品想法'),
  summary: z.string().trim().min(8, '请补充至少 8 个字的问题背景或目标用户'),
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

/** Modal dialog for quickly recording an idea with Zod validation and zero native selects. */
export function CreateIdeaDialog({ open, onClose, onSubmit }: CreateIdeaDialogProps) {
  const [title, setTitle] = useState('');
  const [category, setCategory] = useState<string>('开发工具');
  const [tagsRaw, setTagsRaw] = useState('CLI, 独立开发');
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
    setSummary('');
    setErrors({});
  };

  return (
    <Modal
      open={open}
      onClose={resetAndClose}
      title="随手记录新想法"
      subtitle="默认只保存结构化灵感，不自动触发云端调研或消耗模型额度"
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
      <form id="create-idea-form" noValidate onSubmit={handleFormSubmit} className="space-y-4">
        <div className="space-y-1.5">
          <label
            htmlFor="idea-title"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            一句话标题
          </label>
          <input
            id="idea-title"
            type="text"
            value={title}
            onChange={(event) => {
              setTitle(event.target.value);
              if (errors.title) setErrors((prev) => ({ ...prev, title: undefined }));
            }}
            placeholder="例如：轻量级 PostgreSQL 慢查询日报与一键索引建议器"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.title ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.title}</p>
          ) : null}
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">所属分类</span>
            <PopoverSelect
              ariaLabel="选择想法分类"
              value={category}
              options={CATEGORY_OPTIONS}
              onChange={setCategory}
              className="w-full"
            />
          </div>
          <div className="space-y-1.5">
            <label
              htmlFor="idea-tags"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              标签（逗号分隔）
            </label>
            <input
              id="idea-tags"
              type="text"
              value={tagsRaw}
              onChange={(event) => setTagsRaw(event.target.value)}
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12px] text-[var(--sm-text)] focus:border-[var(--sm-focus-ring)]"
            />
          </div>
        </div>

        <div className="space-y-1.5">
          <label
            htmlFor="idea-summary"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            背景痛点与初步假设
          </label>
          <textarea
            id="idea-summary"
            rows={4}
            value={summary}
            onChange={(event) => {
              setSummary(event.target.value);
              if (errors.summary) setErrors((prev) => ({ ...prev, summary: undefined }));
            }}
            placeholder="记录你想解决什么真实痛点、为什么值得做，后续可随时一键转给云端调研。"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] leading-[1.55] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          {errors.summary ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.summary}</p>
          ) : null}
        </div>
      </form>
    </Modal>
  );
}
