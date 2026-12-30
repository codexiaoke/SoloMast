import type { IdeaCategory } from '@solomast/api-client';
import { useState } from 'react';
import { z } from 'zod';

import { Button } from '../../../../../shared/components/ui/button';
import { ComboboxInput } from '../../../../../shared/components/ui/combobox-input';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { TagInput } from '../../../../../shared/components/ui/tag-input';
import type { CreateIdeaInput } from '../../../api/use-ideas';

const createIdeaSchema = z.object({
  title: z.string().trim().min(1, '请用一句话写下你的想法').max(200, '标题最多 200 个字'),
  category: z.string().trim().max(64, '分类最多 64 个字'),
  summary: z.string().trim().max(5000, '补充说明过长'),
});

export interface CreateIdeaDialogProps {
  open: boolean;
  submitting?: boolean;
  categories: readonly IdeaCategory[];
  existingTags?: readonly string[];
  onClose: () => void;
  onManageCategories?: () => void;
  onSubmit: (input: CreateIdeaInput) => void;
}

const INPUT_CLASS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]';

/** Lightweight modal for capturing an idea with DB-backed custom categories and interactive tag chips. */
export function CreateIdeaDialog({
  open,
  submitting = false,
  categories,
  existingTags = [],
  onClose,
  onManageCategories,
  onSubmit,
}: CreateIdeaDialogProps) {
  const [title, setTitle] = useState('');
  const [summary, setSummary] = useState('');
  const [categoryName, setCategoryName] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [errors, setErrors] = useState<{ title?: string; category?: string }>({});

  const resetAndClose = () => {
    setErrors({});
    onClose();
  };

  const handleFormSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const parsed = createIdeaSchema.safeParse({ title, category: categoryName, summary });
    if (!parsed.success) {
      const flat = parsed.error.flatten().fieldErrors;
      setErrors({ title: flat.title?.[0], category: flat.category?.[0] });
      return;
    }

    const matchedCategory = categories.find(
      (cat) => cat.name.toLowerCase() === parsed.data.category.toLowerCase(),
    );

    onSubmit({
      title: parsed.data.title,
      categoryId: matchedCategory?.id ?? null,
      category: matchedCategory ? matchedCategory.name : parsed.data.category,
      tags,
      summary: parsed.data.summary,
    });
    setTitle('');
    setSummary('');
    setCategoryName('');
    setTags([]);
    setErrors({});
  };

  return (
    <Modal
      open={open}
      onClose={resetAndClose}
      title="记录新想法"
      subtitle="一句话即可保存，不会自动触发云端调研或消耗额度"
      footer={
        <>
          <Button variant="secondary" onClick={resetAndClose} disabled={submitting}>
            取消
          </Button>
          <Button variant="primary" type="submit" form="create-idea-form" disabled={submitting}>
            {submitting ? '保存中…' : '保存想法'}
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
              aria-invalid={Boolean(errors.title)}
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
            <div className="flex items-baseline justify-between gap-2">
              <label
                htmlFor="idea-summary"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                背景与初步思路
              </label>
              <span className="text-[11px] text-[var(--sm-text-muted)]">可选</span>
            </div>
            <textarea
              id="idea-summary"
              rows={3}
              value={summary}
              onChange={(event) => setSummary(event.target.value)}
              placeholder="补充想解决的痛点、目标用户或实现灵感…"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2.5 text-[13px] leading-[1.6] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
          </div>
        </div>

        <div className="space-y-4 border-t border-[var(--sm-hairline)] pt-4">
          <div className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-2">
              <label
                htmlFor="idea-category"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                所属分类
              </label>
              <div className="flex items-center gap-2">
                <span className="text-[11px] text-[var(--sm-text-muted)]">
                  可选，直接输入即新建
                </span>
                {onManageCategories ? (
                  <button
                    type="button"
                    onClick={onManageCategories}
                    className="cursor-pointer text-[11px] font-medium text-[var(--sm-tint-indigo-fg)] hover:underline"
                  >
                    管理分类
                  </button>
                ) : null}
              </div>
            </div>
            <ComboboxInput
              id="idea-category"
              invalid={Boolean(errors.category)}
              ariaLabel="选择或新建想法分类"
              value={categoryName}
              onChange={(next) => {
                setCategoryName(next);
                if (errors.category) setErrors((prev) => ({ ...prev, category: undefined }));
              }}
              suggestions={categories.map((c) => c.name)}
              placeholder={
                categories.length > 0 ? '选择已有分类，或输入新分类名' : '输入新分类名称（可选）'
              }
              emptyHint="当前工作区还没有分类，直接输入名称保存即可自动创建"
            />
            {errors.category ? (
              <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{errors.category}</p>
            ) : null}
          </div>

          <div className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-2">
              <label
                htmlFor="idea-tags"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                标签
              </label>
              <span className="text-[11px] text-[var(--sm-text-muted)]">
                可选，按回车或逗号生成标签
              </span>
            </div>
            <TagInput
              id="idea-tags"
              value={tags}
              onChange={setTags}
              suggestions={existingTags}
              placeholder="输入标签后按回车，如 CLI、AI"
            />
          </div>
        </div>
      </form>
    </Modal>
  );
}
